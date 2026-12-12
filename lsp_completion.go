// ge/lsp_completion.go
//
// The user interface of completion: choosing among the candidates the
// language server returned. editorleaf asks for the candidates (ESC x
// lsp-completion, or a trigger character of the server such as "." typed in
// the editor) and applies the chosen one; this file presents them.
//
// It is built like an IDE's completion list, with the minibuffer for the
// filter:
//
//   - the list is shown at the cursor: under the identifier being completed,
//     or above it when the bottom of the screen is near, at most
//     completionMaxRows rows (it scrolls), and it follows the cursor when the
//     layout moves it;
//   - the minibuffer has the filter, which starts as the identifier already
//     typed, and under it the documentation of the selected candidate;
//   - the selected candidate is marked with ">" and bold.
//
// Keys:
//
//	Up / Down / C-p / C-n  select (and the other keys of the popup menu layer)
//	Enter                  accept the selected candidate
//	Tab                    move between the filter and the documentation
//	                       (the documentation is scrolled with the cursor
//	                       keys while it has the focus)
//	Esc                    close the documentation (Tab opens it again)
//	C-g                    give up
//
// What is typed into the filter after the identifier that was already there
// is not lost when the completion is given up: it goes into the buffer. So
// does a character that cannot be part of an identifier, which gives up the
// completion when typed into the filter ("(" after "fmt.Pr" types "Pr(").
// An automatic completion (a trigger character) also gives up when nothing
// matches the filter any more.

package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/utils"
)

const (
	completionMaxRows = 10 // rows of the list; more candidates scroll
	completionDocRows = 6  // rows the documentation asks for

	completionFilterField = 0
	completionDocField    = 1
)

// completionUI is one completion session: the form in the minibuffer and
// the list at the cursor.
type completionUI struct {
	req     editorleaf.CompletionRequest
	filters []string // what the filter is matched against, per item
	lines   []string // the row of the list, per item

	mb    *editorleaf.MinibufferManagerStruct
	pm    *manager.PopupmenuManagerStruct
	list  *popupmenu.PopupmenuStruct
	docEd *editorleaf.Editorleaf

	filter string // the filter the list was made for
	shown  []int  // shown[row] is the index in req.Items of a row of the list

	selected  int            // the item whose documentation is shown, -1: none
	docShown  bool           // the documentation field is shown
	docFocus  bool           // ... and has the focus
	docs      map[int]string // documentation the server gave on request
	resolving map[int]bool   // requests not answered yet

	closed bool
}

func lspCompletionPicker(req editorleaf.CompletionRequest) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() || len(req.Items) == 0 {
		return
	}

	c := &completionUI{
		req:       req,
		filters:   make([]string, len(req.Items)),
		lines:     make([]string, len(req.Items)),
		mb:        mb,
		pm:        manager.NewPopupmenuManager(),
		selected:  -1,
		docShown:  true,
		docs:      map[int]string{},
		resolving: map[int]bool{},
	}
	for i, it := range req.Items {
		c.filters[i] = it.Filter
		if c.filters[i] == "" {
			c.filters[i] = it.Label
		}
		c.lines[i] = completionLine(it)
	}

	session := editorleaf.NewFormSession([]string{"Complete: ", "Doc: "}, func(field int, km *keychord.RootNode, ed *editorleaf.Editorleaf) {
		if field == completionFilterField {
			c.bindFilter(km, ed)
			return
		}
		c.docEd = ed
		c.bindDoc(km, ed)
	})
	session.Header = c.header
	session.Fields[completionDocField].Rows = completionDocRows

	pmSession := popupmenu.NewSession([]string{}, nil)
	c.list = pmSession.Popupmenu
	c.list.SetAnchor(req.Anchor, completionMaxRows)
	c.list.SetOnSelect(c.onSelect)
	c.pm.Start(pmSession)

	// C-g: before the minibuffer and the list (see Priority), to keep
	// what was typed.
	gecore.CancelManager().Register(c)

	mb.Start(session, func(keychord.KeyDispatchTransition) {
		if !c.closed {
			c.refilter()
		}
	})
	mb.SetFieldStringAtEnd(completionFilterField, req.Prefix)
	c.filter = "\x00" // not a filter: the first refilter makes the list
	c.refilter()

	overlay.OverlayManager().Layout(screen.Get().Rect)
}

// bindFilter maps the keys of the filter field.
func (c *completionUI) bindFilter(km *keychord.RootNode, ed *editorleaf.Editorleaf) {
	KeysetMinibufferCommon(km, ed)

	km.Bind("Enter").Do(c.accept)
	km.Bind("Tab").Do(func() {
		c.showDoc(true)
		c.focusDoc(true)
	})
	// Esc alone: none of the keys that begin with it (ESC x, ...) while
	// the completion is open.
	km.Bind("Esc").Do(func() { c.showDoc(false) })

	// A character that cannot be part of an identifier ends the
	// completion and goes into the buffer, after what was typed.
	km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
		if ev.Key() != tcell.KeyRune || ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return "", keychord.DispatchNotFound
		}
		s := ev.Str()
		r, _ := utf8.DecodeRuneInString(s)
		if s == "" || isIdentifierRune(r) {
			return "", keychord.DispatchNotFound
		}
		c.giveUp(s)
		return s, keychord.DispatchExecuted
	})
}

// bindDoc maps the keys of the documentation field: a viewer, whose text
// cannot be changed.
func (c *completionUI) bindDoc(km *keychord.RootNode, ed *editorleaf.Editorleaf) {
	view := keychord.NewRootNode()

	view.Bind("Enter").Do(c.accept)
	view.Bind("Tab").Do(func() { c.focusDoc(false) })
	view.Bind("Esc").Do(func() { c.showDoc(false) })

	view.Bind("Down").Do(ed.MoveCursorNextLine)
	view.Bind("Ctrl+N").Do(ed.MoveCursorNextLine)
	view.Bind("Up").Do(ed.MoveCursorPrevLine)
	view.Bind("Ctrl+P").Do(ed.MoveCursorPrevLine)
	view.Bind("Right").Do(ed.MoveCursorForward)
	view.Bind("Ctrl+F").Do(ed.MoveCursorForward)
	view.Bind("Left").Do(ed.MoveCursorBackward)
	view.Bind("Ctrl+B").Do(ed.MoveCursorBackward)
	view.Bind("PgDn").Do(ed.MoveViewHalfForward)
	view.Bind("Ctrl+V").Do(ed.MoveViewHalfForward)
	view.Bind("PgUp").Do(ed.MoveViewHalfBackward)
	view.Bind("Alt+v").Do(ed.MoveViewHalfBackward)
	view.Bind("Home").Do(ed.MoveCursorBeginningOfLine)
	view.Bind("Ctrl+A").Do(ed.MoveCursorBeginningOfLogicalLine)
	view.Bind("End").Do(ed.MoveCursorEndOfLine)
	view.Bind("Ctrl+E").Do(ed.MoveCursorEndOfLogicalLine)
	view.Bind("Alt+o").Do(ed.OpenURL)

	// What the viewer does not know is taken and dropped, as in the hover
	// viewer: nothing is typed into the documentation.
	km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
		return viewerDispatch(view, ev)
	})
}

// header is the first row of the form: how many candidates match, and the
// keys.
func (c *completionUI) header() string {
	keys := "Enter:accept  Tab:doc  C-g:cancel"
	switch {
	case c.docFocus:
		keys = "Enter:accept  Tab:filter  Esc:close doc  C-g:cancel"
	case c.docShown:
		keys = "Enter:accept  Tab:doc  Esc:close doc  C-g:cancel"
	}
	return fmt.Sprintf("Completion %d/%d  %s", len(c.shown), len(c.req.Items), keys)
}

// refilter makes the list for the text of the filter field, when it
// changed.
func (c *completionUI) refilter() {
	filter := string(c.mb.FieldBytes(completionFilterField))
	if filter == c.filter {
		return
	}
	c.filter = filter

	// The items that start with what is typed come first, then those that
	// have it at the start of a word, anywhere, by the initials of their
	// words, and last those that only have its characters scattered in
	// order (utils.MatchRankLoose: a typing slip still finds the item). The
	// order of the server is kept among the same rank.
	c.shown = utils.RankIndexes(len(c.lines), maxPickerRows, func(i int) int {
		return utils.MatchRankLoose(c.filters[i], filter)
	})
	rows := make([]string, len(c.shown))
	for k, i := range c.shown {
		rows[k] = c.lines[i]
	}

	// Nothing matches what is being typed: an automatic completion gets
	// out of the way, and the text goes into the buffer.
	if len(rows) == 0 && c.req.Auto {
		c.giveUp("")
		return
	}
	c.pm.SetItems(rows) // calls onSelect
}

// onSelect shows the documentation of the item on the selected row.
func (c *completionUI) onSelect(row int) {
	item := -1
	if row >= 0 && row < len(c.shown) {
		item = c.shown[row]
	}
	if item == c.selected {
		return // the documentation stays where it is scrolled to
	}
	c.selected = item
	c.updateDoc()
}

// updateDoc puts the documentation of the selected item in the
// documentation field, asking the server for it when it has not sent it.
func (c *completionUI) updateDoc() {
	if c.closed || c.docEd == nil {
		return
	}
	text, ask := "", false
	if i := c.selected; i >= 0 {
		it := c.req.Items[i]
		doc, ok := it.Documentation, it.Documentation != ""
		if !ok {
			doc, ok = c.docs[i]
		}
		switch {
		case ok && doc != "":
		case !ok && it.Resolve != nil:
			doc = "…"
			ask = true
		default:
			doc = "(no documentation)"
		}
		text = doc
		if it.Detail != "" {
			text = it.Detail + "\n" + doc
		}
	}
	c.mb.SetFieldString(completionDocField, text)
	c.docEd.MoveCursorBeginningOfFile()

	// After the text is set: the answer may come at once.
	if ask {
		c.resolve(c.selected)
	}
}

// resolve asks the server for the documentation of item i, once.
func (c *completionUI) resolve(i int) {
	if c.resolving[i] {
		return
	}
	c.resolving[i] = true
	c.req.Items[i].Resolve(func(doc string, err error) {
		delete(c.resolving, i)
		if err != nil {
			doc = ""
		}
		c.docs[i] = strings.TrimSpace(doc)
		if !c.closed && c.selected == i {
			c.updateDoc()
		}
	})
}

// showDoc shows or hides the documentation field. Hiding it gives the
// focus back to the filter.
func (c *completionUI) showDoc(b bool) {
	if c.closed || c.docShown == b {
		return
	}
	if !b {
		c.focusDoc(false)
	}
	c.docShown = b
	c.mb.SetFieldHidden(completionDocField, !b)
	overlay.OverlayManager().Layout(screen.Get().Rect)
}

// focusDoc moves the focus to the documentation (true) or to the filter.
// While the documentation has it, the cursor keys scroll it instead of
// selecting candidates.
func (c *completionUI) focusDoc(b bool) {
	if c.closed || (b && !c.docShown) {
		return
	}
	c.docFocus = b
	if b {
		c.mb.FocusField(completionDocField)
	} else {
		c.mb.FocusField(completionFilterField)
	}
	c.list.SetKeysEnabled(!b)
}

// accept applies the selected candidate.
func (c *completionUI) accept() {
	row, _ := c.pm.GetItem()
	if row < 0 || row >= len(c.shown) {
		return
	}
	item := c.req.Items[c.shown[row]]
	c.close()
	c.req.Accept(item)
}

// giveUp ends the completion without a candidate. What was typed into the
// filter after the initial identifier, then extra, go into the buffer.
func (c *completionUI) giveUp(extra string) {
	typed := c.typed()
	c.close()
	if c.req.Type != nil {
		c.req.Type(typed + extra)
	}
}

// typed is what was typed into the filter after the initial identifier;
// "" if that was edited away.
func (c *completionUI) typed() string {
	if f := string(c.mb.FieldBytes(completionFilterField)); strings.HasPrefix(f, c.req.Prefix) {
		return f[len(c.req.Prefix):]
	}
	return ""
}

func (c *completionUI) close() {
	if c.closed {
		return
	}
	c.closed = true
	gecore.CancelManager().Unregister(c)
	c.pm.Close()
	c.mb.Close()
}

// gecore.Cancelable: C-g. The Cancel Manager cancels the minibuffer and
// the list itself, after this (Priority): they are not closed here, nor is
// this unregistered, which would change the list it is going through.

func (c *completionUI) Cancel() {
	if c.closed {
		return
	}
	typed := c.typed()
	c.closed = true
	if c.req.Type != nil {
		c.req.Type(typed)
	}
}

func (c *completionUI) IsActive() bool { return !c.closed }
func (c *completionUI) Priority() int  { return 0 }

func isIdentifierRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// completionLine is one line of the list: the label, then what kind of thing
// it is and its detail (a signature, a type), when there is any.
func completionLine(it editorleaf.CompletionItem) string {
	switch {
	case it.Kind != "" && it.Detail != "":
		return fmt.Sprintf("%s  %s  %s", it.Label, it.Kind, it.Detail)
	case it.Kind != "":
		return fmt.Sprintf("%s  %s", it.Label, it.Kind)
	case it.Detail != "":
		return fmt.Sprintf("%s  %s", it.Label, it.Detail)
	}
	return it.Label
}
