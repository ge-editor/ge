// ge/org_mode.go
//
// The keys of the Org mode (language/org), in an editor that shows an Org
// buffer (editorleaf.RegisterModeKeymap). Linking language/org also
// registers its parser: the colors, the outline and the ranges that fold
// (pure Go: in every build).

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/syntax"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/language/org"
	"github.com/ge-editor/theme"
)

func init() {
	editorleaf.RegisterModeKeymap("Org", keysetOrg)
	editorleaf.RegisterModeCommands("Org", orgCommands)
}

// orgCommands are the ESC x commands of an Org buffer.
func orgCommands(editor *editorleaf.Editorleaf) []*editorleaf.Command {
	export := func(name, desc string, f org.Format) *editorleaf.Command {
		return &editorleaf.Command{
			CommandName:        name,
			CommandDescription: desc,
			Run: func(context.Context, []string) (bool, error) {
				exportOrg(editor, f)
				return true, nil
			},
		}
	}
	return []*editorleaf.Command{
		{
			CommandName:        "org-toggle-link-display",
			CommandDescription: "Show the links as [[target][description]], or only their descriptions",
			Run: func(context.Context, []string) (bool, error) {
				editor.SetConceal(!editor.Concealing())
				if editor.Concealing() {
					gecore.Echo.AddText("Links show their descriptions")
				} else {
					gecore.Echo.AddText("Links are shown as they are written")
				}
				return true, nil
			},
		},
		export("org-export-markdown", "Export the Org file as Markdown (FILE.md beside it)", org.Markdown),
		export("org-export-html", "Export the Org file as an HTML page (FILE.html beside it)", org.HTML),
	}
}

// exportOrg writes the text of the buffer of editor (as it is, saved or
// not) in format f, to the file of the buffer with the extension of f.
func exportOrg(editor *editorleaf.Editorleaf, f org.Format) {
	src := editor.GetPath()
	if src == "" || !filepath.IsAbs(src) {
		orgError(errors.New("The buffer has no file: save it first"))
		return
	}
	dst := strings.TrimSuffix(src, filepath.Ext(src)) + f.Ext()
	if err := os.WriteFile(dst, org.Export(orgRows(editor), f), 0o644); err != nil {
		orgError(err)
		return
	}
	gecore.Echo.AddText("Exported to " + dst)
}

// keysetOrg binds the keys of the Org mode for editor.
//
//	Tab        on a headline: cycle its subtree (FOLDED, CHILDREN, SUBTREE);
//	           elsewhere the editor's Tab
//	S-Tab      cycle the document (OVERVIEW, CONTENTS, SHOW ALL)
//	C-c C-n / C-c C-p   next / previous visible headline
//	C-c C-f / C-c C-b   next / previous headline of the same level
//	C-c C-u    up to the parent headline
//	M-Left / M-Right       promote / demote the headline; in a list,
//	                       outdent / indent the item
//	M-S-Left / M-S-Right   promote / demote the subtree; the item with
//	                       its children
//	M-Up / M-Down          move the subtree (the item) before / after its
//	                       sibling
//	M-RET      a new headline after the subtree, at its level; in a list,
//	           a new item after the item
//	M-S-RET    the same with a TODO keyword; with a checkbox
//	C-c C-c    on a checkbox: check / uncheck it; on an item: make the
//	           numbers and the statistics right; on a headline: the tags;
//	           in a table: align it
//	           on #+TBLFM: compute the formulas of the table
//	C-c *      in a table: compute its formulas
//	Tab / S-Tab / RET  in a table: align it and go to the next / previous
//	           cell / the next row (a new row after the last)
//	C-c C-t    cycle the TODO keyword
//	S-Up / S-Down   raise / lower the priority
//	C-c ,      set the priority (A-C; nothing removes it)
//	C-c C-q    set the tags
//	C-c C-s / C-c C-d   set SCHEDULED / DEADLINE
//	S-Up / S-Down       on a timestamp: change the part under the cursor
//	C-c C-x p  set a property
//	C-c C-o, M-o   follow the link at the cursor
//	C-c C-l    insert a link, or edit the one at the cursor
func keysetOrg(km *keychord.RootNode, editor *editorleaf.Editorleaf) {
	km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return "", keychord.DispatchNotFound
		}
		eb := editor.EditBuffer()
		row := editor.CursorRowIndex()
		if eb == nil || row >= eb.Rows().Length() {
			return "", keychord.DispatchNotFound
		}
		line := []byte((*eb.Rows())[row])
		inTable := org.IsTableRow(line)
		tableKey := func(name string, f func([][]byte, int, int) (org.Edit, error)) (string, keychord.KeyDispatchTransition) {
			pos := editor.GetRowsPos()
			ed, err := f(orgRows(editor), pos.RowIndex, pos.ColIndex)
			if err != nil {
				orgError(err)
			} else {
				applyOrgEdit(editor, ed)
			}
			return name, keychord.DispatchExecuted
		}
		shift := ev.Modifiers()&tcell.ModShift != 0
		switch {
		case ev.Key() == tcell.KeyTab && !shift && inTable:
			return tableKey("Tab", org.TableNextCell)
		case ev.Key() == tcell.KeyTab && !shift:
			if !org.IsHeadline(line) {
				return "", keychord.DispatchNotFound
			}
			echoOrgState(org.Cycle(editor))
			return "Tab", keychord.DispatchExecuted
		case (ev.Key() == tcell.KeyBacktab || ev.Key() == tcell.KeyTab) && inTable:
			return tableKey("S-Tab", org.TablePrevCell)
		case ev.Key() == tcell.KeyBacktab || ev.Key() == tcell.KeyTab:
			echoOrgState(org.GlobalCycle(editor))
			return "S-Tab", keychord.DispatchExecuted
		case ev.Key() == tcell.KeyEnter && !shift && inTable:
			return tableKey("Enter", org.TableNextRow)
		}
		return "", keychord.DispatchNotFound
	})

	// Navigation.
	visible := func(row int) bool { return !editor.RowHidden(row) }
	jump := func(find func(rows [][]byte, row int) (int, error)) func() {
		return func() {
			row, err := find(orgRows(editor), editor.CursorRowIndex())
			if err != nil {
				orgError(err)
				return
			}
			editor.SetRowsPos(editbuffer.RowsPos{RowIndex: row})
		}
	}
	km.Bind("Ctrl+C", "Ctrl+N").Do(jump(func(rows [][]byte, row int) (int, error) { return org.NextHeading(rows, row, visible) }))
	km.Bind("Ctrl+C", "Ctrl+P").Do(jump(func(rows [][]byte, row int) (int, error) { return org.PrevHeading(rows, row, visible) }))
	km.Bind("Ctrl+C", "Ctrl+F").Do(jump(org.ForwardSameLevel))
	km.Bind("Ctrl+C", "Ctrl+B").Do(jump(org.BackwardSameLevel))
	km.Bind("Ctrl+C", "Ctrl+U").Do(jump(org.UpHeading))

	// Structure.
	edit := func(f func(rows [][]byte, row, col int) (org.Edit, error)) func() {
		return func() {
			pos := editor.GetRowsPos()
			ed, err := f(orgRows(editor), pos.RowIndex, pos.ColIndex)
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
		}
	}
	// On a headline the headline command, in a list the list command.
	either := func(headline, item func([][]byte, int, int) (org.Edit, error)) func([][]byte, int, int) (org.Edit, error) {
		return func(rows [][]byte, row, col int) (org.Edit, error) {
			if !org.IsHeadline(rows[row]) && org.InList(rows, row) {
				return item(rows, row, col)
			}
			return headline(rows, row, col)
		}
	}
	shiftItem := func(delta int, children bool) func([][]byte, int, int) (org.Edit, error) {
		return func(rows [][]byte, row, col int) (org.Edit, error) {
			return org.ShiftItem(rows, row, col, delta, children)
		}
	}
	moveItem := func(delta int) func([][]byte, int, int) (org.Edit, error) {
		return func(rows [][]byte, row, col int) (org.Edit, error) { return org.MoveItem(rows, row, col, delta) }
	}
	km.Bind("Alt+Left").Do(edit(either(org.PromoteHeadline, shiftItem(-1, false))))
	km.Bind("Alt+Right").Do(edit(either(org.DemoteHeadline, shiftItem(+1, false))))
	km.Bind("Alt+Shift+Left").Do(edit(either(org.PromoteSubtree, shiftItem(-1, true))))
	km.Bind("Alt+Shift+Right").Do(edit(either(org.DemoteSubtree, shiftItem(+1, true))))
	km.Bind("Alt+Up").Do(edit(either(org.MoveSubtreeUp, moveItem(-1))))
	km.Bind("Alt+Down").Do(edit(either(org.MoveSubtreeDown, moveItem(+1))))
	insert := func(todo bool) func([][]byte, int, int) (org.Edit, error) {
		return func(rows [][]byte, row, _ int) (org.Edit, error) {
			if !org.IsHeadline(rows[row]) && org.InList(rows, row) {
				return org.InsertItem(rows, row, todo)
			}
			if todo {
				return org.InsertTodoHeading(rows, row), nil
			}
			return org.InsertHeading(rows, row), nil
		}
	}
	km.Bind("Alt+Enter").Do(edit(insert(false)))
	km.Bind("Alt+Shift+Enter").Do(edit(insert(true)))

	// C-c C-c: what fits where the cursor is.
	km.Bind("Ctrl+C", "Ctrl+C").Do(func() {
		pos := editor.GetRowsPos()
		rows := orgRows(editor)
		if org.IsTBLFM(rows[pos.RowIndex]) {
			recalcOrgTable(editor)
			return
		}
		if org.IsTableRow(rows[pos.RowIndex]) {
			ed, err := org.AlignTable(rows, pos.RowIndex, pos.ColIndex)
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
			return
		}
		if org.IsHeadline(rows[pos.RowIndex]) {
			promptOrgTags(editor)
			return
		}
		if !org.InList(rows, pos.RowIndex) {
			orgError(errors.New("Nothing to do here"))
			return
		}
		ed, err := org.ToggleCheckbox(rows, pos.RowIndex, pos.ColIndex)
		if errors.Is(err, org.ErrNoCheckbox) {
			ed, err = org.RepairList(rows, pos.RowIndex, pos.ColIndex)
		}
		if err != nil {
			orgError(err)
			return
		}
		applyOrgEdit(editor, ed)
	})

	// TODO, priority, tags.
	km.Bind("Ctrl+C", "Ctrl+T").Do(edit(org.CycleTodo))
	// S-Up / S-Down: the timestamp at the cursor, else the priority of
	// the headline.
	shift := func(delta int, priority func([][]byte, int, int) (org.Edit, error)) func([][]byte, int, int) (org.Edit, error) {
		return func(rows [][]byte, row, col int) (org.Edit, error) {
			if _, _, ok := org.TimestampAt(rows[row], col); ok {
				return org.ShiftTimestamp(rows, row, col, delta)
			}
			if !org.IsHeadline(rows[row]) {
				return org.Edit{}, org.ErrNoTimestamp
			}
			return priority(rows, row, col)
		}
	}
	km.Bind("Shift+Up").Do(edit(shift(+1, org.PriorityUp)))
	km.Bind("Shift+Down").Do(edit(shift(-1, org.PriorityDown)))
	// C-c , is also the zoom out of the images (keyset_editorleaf_common.go):
	// on an image it makes the image smaller, as in the other modes.
	km.Bind("Ctrl+C", ",").Do(func() {
		if editor.OnEmbed() {
			editor.EmbedZoomOut()
			return
		}
		promptOrgPriority(editor)
	})
	km.Bind("Ctrl+C", "Ctrl+Q").Do(func() { promptOrgTags(editor) })

	km.Bind("Ctrl+C", "*").Do(func() { recalcOrgTable(editor) })

	// SCHEDULED, DEADLINE, properties.
	km.Bind("Ctrl+C", "Ctrl+S").Do(func() { promptOrgPlanning(editor, "SCHEDULED") })
	km.Bind("Ctrl+C", "Ctrl+D").Do(func() { promptOrgPlanning(editor, "DEADLINE") })
	km.Bind("Ctrl+C", "Ctrl+X", "p").Do(func() { promptOrgProperty(editor) })

	// Links.
	km.Bind("Ctrl+C", "Ctrl+O").Do(func() { followOrgLink(editor, false) })
	km.Bind("Alt+o").Do(func() { followOrgLink(editor, true) })
	km.Bind("Ctrl+C", "Ctrl+L").Do(func() { promptOrgLink(editor) })
}

func echoOrgState(state string) {
	if state != "" {
		gecore.Echo.AddText(state)
	}
}

func orgError(err error) {
	gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
}

// orgRows returns the rows of the buffer of editor, for the commands of
// language/org (which do not change them).
func orgRows(editor *editorleaf.Editorleaf) [][]byte {
	rows := editor.EditBuffer().Rows()
	out := make([][]byte, rows.Length())
	for i := range out {
		out[i] = []byte((*rows)[i])
	}
	return out
}

// applyOrgEdit makes the change ed in the buffer of editor, as one undo
// step, and puts the cursor where it says. The ranges that were folded in
// the rows it moves are folded again where they are now.
func applyOrgEdit(editor *editorleaf.Editorleaf, ed org.Edit) {
	if reason := editor.EditBuffer().ReadonlyReason(); reason != "" {
		orgError(errors.New(reason))
		return
	}
	type mark struct {
		row  int
		kind string
	}
	var keep []mark
	for _, f := range editor.Folds() {
		if !editor.IsFolded(f) {
			continue
		}
		for _, m := range ed.Moves {
			if f.Start >= m.From && f.Start < m.From+m.Count {
				keep = append(keep, mark{f.Start - m.From + m.To, f.Kind})
				break
			}
		}
	}

	if err := editor.ReplaceRows(ed.Start, ed.End, ed.Rows); err != nil {
		orgError(err)
		return
	}
	editor.SetRowsPos(editbuffer.RowsPos{RowIndex: ed.CursorRow, ColIndex: ed.CursorCol})

	if len(keep) > 0 {
		want := map[mark]bool{}
		for _, k := range keep {
			want[k] = true
		}
		var fold []syntax.Fold
		for _, f := range editor.Folds() {
			if want[mark{f.Start, f.Kind}] {
				fold = append(fold, f)
			}
		}
		editor.ApplyFolds(fold, nil)
	}
}

// promptOrgPriority asks for the priority of the headline at the cursor:
// a letter from A to C; nothing removes it.
func promptOrgPriority(editor *editorleaf.Editorleaf) {
	pos := editor.GetRowsPos()
	if _, err := org.HeadlineTags(orgRows(editor), pos.RowIndex); err != nil {
		orgError(err)
		return
	}
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(fmt.Sprintf("Priority %c-%c, empty to remove: ", org.PriorityHighest, org.PriorityLowest), func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			s := strings.ToUpper(strings.TrimSpace(string(b)))
			mb.Close()
			var p byte
			switch {
			case s == "":
			case len(s) == 1 && s[0] >= org.PriorityHighest && s[0] <= org.PriorityLowest:
				p = s[0]
			default:
				orgError(fmt.Errorf("Priority must be %c-%c", org.PriorityHighest, org.PriorityLowest))
				return
			}
			ed, err := org.SetPriority(orgRows(editor), pos.RowIndex, pos.ColIndex, p)
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
		})
	})
	mb.Start(session, nil)
}

// promptOrgTags asks for the tags of the headline at the cursor, starting
// with the tags it has. The tags of the file are offered in the prompt.
func promptOrgTags(editor *editorleaf.Editorleaf) {
	pos := editor.GetRowsPos()
	rows := orgRows(editor)
	tags, err := org.HeadlineTags(rows, pos.RowIndex)
	if err != nil {
		orgError(err)
		return
	}
	prompt := "Tags: "
	if all := org.AllTags(rows); len(all) > 0 {
		prompt = fmt.Sprintf("Tags (%s): ", strings.Join(all, " "))
	}
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			mb.Close()
			tags, err := org.ParseTags(string(b))
			if err != nil {
				orgError(err)
				return
			}
			ed, err := org.SetTags(orgRows(editor), pos.RowIndex, pos.ColIndex, tags)
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
		})
	})
	mb.Start(session, nil)
	if len(tags) > 0 {
		mb.SetString(":" + strings.Join(tags, ":") + ":")
	}
	mb.Editor().MoveCursorEndOfFile()
}

// promptOrgPlanning asks for the date of keyword ("SCHEDULED", "DEADLINE")
// of the entry at the cursor (see org.ParseDateInput); nothing removes it.
func promptOrgPlanning(editor *editorleaf.Editorleaf, keyword string) {
	pos := editor.GetRowsPos()
	current, err := org.PlanningStamp(orgRows(editor), pos.RowIndex, keyword)
	if err != nil {
		orgError(err)
		return
	}
	prompt := fmt.Sprintf("%s (date, +3d, fri, 10:00; empty removes): ", strings.ToLower(keyword))
	if current != "" {
		prompt = fmt.Sprintf("%s %s (date, +3d, fri, 10:00; empty removes): ", strings.ToLower(keyword), current)
	}
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			input := strings.TrimSpace(string(b))
			stamp := ""
			if input != "" {
				ts, err := org.ParseDateInput(input, time.Now())
				if err != nil {
					gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
					return // the prompt stays: fix what was typed
				}
				stamp = ts.String()
			}
			mb.Close()
			ed, err := org.SetPlanning(orgRows(editor), pos.RowIndex, pos.ColIndex, keyword, stamp)
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
			if stamp != "" {
				gecore.Echo.AddText(keyword + ": " + stamp)
			}
		})
	})
	mb.Start(session, nil)
}

// promptOrgProperty asks for the name of a property of the entry at the
// cursor, then for its value (its value now to begin with); an empty value
// removes it.
func promptOrgProperty(editor *editorleaf.Editorleaf) {
	pos := editor.GetRowsPos()
	rows := orgRows(editor)
	props, err := org.Properties(rows, pos.RowIndex)
	if err != nil {
		orgError(err)
		return
	}
	prompt := "Property: "
	if keys := org.AllPropertyKeys(rows); len(keys) > 0 {
		prompt = fmt.Sprintf("Property (%s): ", strings.Join(keys, " "))
	}
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			key := strings.TrimSpace(string(b))
			if !org.ValidPropertyKey(key) {
				gecore.Echo.AddText("A property name has no blank and no ':'").WithStyle(theme.ColorEchoRed)
				return
			}
			mb.Close()
			current := ""
			for _, p := range props {
				if strings.EqualFold(p[0], key) {
					current = p[1]
				}
			}
			promptOrgPropertyValue(editor, pos, key, current)
		})
	})
	mb.Start(session, nil)
}

func promptOrgPropertyValue(editor *editorleaf.Editorleaf, pos editbuffer.RowsPos, key, current string) {
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(fmt.Sprintf("Value of %s (empty removes): ", key), func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			mb.Close()
			ed, err := org.SetProperty(orgRows(editor), pos.RowIndex, pos.ColIndex, key, strings.TrimSpace(string(b)))
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
		})
	})
	mb.Start(session, nil)
	if current != "" {
		mb.SetString(current)
		mb.Editor().MoveCursorEndOfFile()
	}
}

// followOrgLink follows the link at the cursor (org.LinkAt): a URL is
// opened by the system, a file in this pane (at the place its search
// points to), a place of this document is gone to. A mark is left where the
// cursor was, to come back. Off a link, orURL hands over to the editor's
// M-o (a URL in any text).
func followOrgLink(editor *editorleaf.Editorleaf, orURL bool) {
	// On an image shown inline: its file with its application.
	if editor.OpenEmbedExternally() {
		return
	}
	pos := editor.GetRowsPos()
	rows := orgRows(editor)
	l, ok := org.LinkAt(rows[pos.RowIndex], pos.ColIndex)
	if !ok {
		if orURL {
			editor.OpenURL()
			return
		}
		orgError(errors.New("No link at the cursor"))
		return
	}

	dest := org.ResolveLink(l.Target)
	switch dest.Kind {
	case org.LinkExternal:
		editor.OpenURLString(dest.URL)

	case org.LinkInternal:
		row, col, err := org.FindLinkTarget(rows, dest.Search)
		if err != nil {
			orgError(fmt.Errorf("%w: %s", err, l.Target))
			return
		}
		editor.SetMarkAtCursor()
		editor.SetRowsPos(editbuffer.RowsPos{RowIndex: row, ColIndex: col})

	case org.LinkFile:
		path := expandTilde(dest.Path)
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(editor.GetPath()), path)
		}
		// An image is opened with its application, not as text.
		if editorleaf.IsImageFile(path) {
			editor.OpenFileExternally(path)
			return
		}
		editor.SetMarkAtCursor()
		if _, err := editor.OpenFile(path); err != nil {
			orgError(err)
			return
		}
		if dest.Search == "" {
			return
		}
		row, col, err := org.FindLinkTarget(orgRows(editor), dest.Search)
		if err != nil {
			orgError(fmt.Errorf("%w: %s", err, dest.Search))
			return
		}
		editor.SetRowsPos(editbuffer.RowsPos{RowIndex: row, ColIndex: col})
	}
}

// promptOrgLink asks for the target of a link, then for its description,
// and puts the link at the cursor; on a link, they begin as its target and
// description and the link is changed.
func promptOrgLink(editor *editorleaf.Editorleaf) {
	pos := editor.GetRowsPos()
	l, _ := org.LinkAt(orgRows(editor)[pos.RowIndex], pos.ColIndex)
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession("Link (URL, file:path::search, *Heading, #id): ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			target := strings.TrimSpace(string(b))
			if target == "" {
				return
			}
			mb.Close()
			promptOrgLinkDesc(editor, pos, target, l.Desc)
		})
	})
	mb.Start(session, nil)
	if l.Target != "" {
		mb.SetString(l.Target)
		mb.Editor().MoveCursorEndOfFile()
	}
}

func promptOrgLinkDesc(editor *editorleaf.Editorleaf, pos editbuffer.RowsPos, target, desc string) {
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession("Description (empty: none): ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			b, _, _ := mb.GetBytes()
			mb.Close()
			ed, err := org.SetLink(orgRows(editor), pos.RowIndex, pos.ColIndex, target, strings.TrimSpace(string(b)))
			if err != nil {
				orgError(err)
				return
			}
			applyOrgEdit(editor, ed)
		})
	})
	mb.Start(session, nil)
	if desc != "" {
		mb.SetString(desc)
		mb.Editor().MoveCursorEndOfFile()
	}
}

// recalcOrgTable computes the #+TBLFM: formulas of the table at the cursor.
// A formula that cannot be read is told, the others are computed.
func recalcOrgTable(editor *editorleaf.Editorleaf) {
	pos := editor.GetRowsPos()
	ed, err := org.RecalcTable(orgRows(editor), pos.RowIndex, pos.ColIndex)
	if ed.Rows != nil || ed.End > ed.Start {
		applyOrgEdit(editor, ed)
	}
	if err != nil {
		orgError(err)
	}
}
