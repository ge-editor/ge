package main

import (
	"context"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/mode"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/keychord"
)

// caseSelectMode is the key handling of the case-select mode (the range, the
// case state and the drawing are in editorleaf/case_select.go).
//
//	F4       select the word around the cursor (not in the mode yet), or
//	         change the case of the selection (in the mode)
//	Alt+F4   select the text between the last mark and the cursor if it is
//	         at most 256 bytes, else as F4
//	Delete, C-d   (in the mode) delete the selection and leave the mode; the
//	         text stays in the kill buffer
//
// Any key other than F4, Delete and C-d leaves the mode, and is then handled as usual (see
// PassThrough). C-g leaves it too, as it does every mode.
//
// In a minibuffer (the fields of the search form, ESC x, ...) the mode works
// on the text of the field: it takes the keys before the minibuffer
// (mode.InputOverMinibuffer), a key that leaves it goes to the minibuffer
// (leaveModeOverMinibuffer), C-g leaves the mode only, and the session is
// told of each change (the search form searches again).
type caseSelectMode struct {
	editor *editorleaf.Editorleaf
	root   *keychord.RootNode

	// inMinibuffer: editor is the field of the active minibuffer.
	inMinibuffer bool
	// usage is what the echo line showed before the mode (the keys of the
	// minibuffer session), shown again when it is left.
	usage []string

	// cancelKeys recognizes C-g, which is not a key that passes through:
	// the cancel layer leaves the mode with it.
	cancelKeys *keychord.RootNode
	cancelHit  bool

	// deleteKeys recognizes Delete and C-d the way the key maps do (a
	// terminal reports C-d in more than one form); deleteHit is set by it
	// for the key that PassThrough looked at last.
	deleteKeys *keychord.RootNode
	deleteHit  bool
}

func newCaseSelectMode(editor *editorleaf.Editorleaf) *caseSelectMode {
	m := &caseSelectMode{
		editor: editor,
		root:   keychord.NewRootNode(),
	}
	m.root.BindKeyEvent(m.handleKey)

	m.deleteKeys = keychord.NewRootNode()
	hit := func() { m.deleteHit = true }
	m.deleteKeys.Bind("Delete").Do(hit)
	m.deleteKeys.Bind("Ctrl+d").Do(hit)
	m.deleteKeys.Bind("Ctrl+w").Do(hit)

	m.cancelKeys = keychord.NewRootNode()
	m.cancelKeys.Bind("Ctrl+G").Do(func() { m.cancelHit = true })

	mb := editorleaf.MinibufferManager()
	m.inMinibuffer = mb.IsActive() && mb.Editor() == editor
	return m
}

// changed tells the minibuffer session that the text of its field changed,
// and lays the overlays out again (the field may be higher or lower).
func (m *caseSelectMode) changed() {
	if !m.inMinibuffer {
		return
	}
	editorleaf.MinibufferManager().TextChanged()
	overlay.OverlayManager().Layout(screen.Get().Rect)
}

// startCaseSelect is what F4 and Alt+F4 do outside the mode: make the range
// and enter the mode. When there is no range nothing is entered.
func startCaseSelect(editor *editorleaf.Editorleaf, fromMark bool) {
	if modeManager.IsInMode() {
		return
	}
	if !editor.BeginCaseSelect(fromMark) {
		return
	}
	modeManager.Push(newCaseSelectMode(editor))
}

func isPlainF4(ev tcell.EventKey) bool {
	return ev.Key() == tcell.KeyF4 && ev.Modifiers() == tcell.ModNone
}

// handleKey runs for the keys that PassThrough did not send away: F4,
// Delete and C-d.
func (m *caseSelectMode) handleKey(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
	switch {
	case isPlainF4(ev):
		m.editor.ToggleCaseSelect()
		m.changed()
		return "", keychord.DispatchExecuted

	case m.deleteHit:
		m.deleteHit = false
		m.editor.DeleteCaseSelect()
		modeManager.Cancel() // WillExit ends the selection
		m.changed()
		return "", keychord.DispatchExecuted
	}
	return "", keychord.DispatchNotFound
}

// PassThrough implements mode.PassThrough: every key but F4, Delete and C-d
// leaves the mode and is handled as if the mode had not been there. That
// includes Alt+F4, which then selects again from the mark.
func (m *caseSelectMode) PassThrough(ev tcell.EventKey) bool {
	m.deleteHit, m.cancelHit = false, false
	m.deleteKeys.Dispatch(ev)
	m.deleteKeys.Reset()
	m.cancelKeys.Dispatch(ev)
	m.cancelKeys.Reset()
	return !isPlainF4(ev) && !m.deleteHit && !m.cancelHit
}

// OverMinibuffer implements mode.InputOverMinibuffer: in a minibuffer the
// mode gets the keys before it.
func (m *caseSelectMode) OverMinibuffer() bool { return m.inMinibuffer }

var (
	_ mode.PassThrough         = (*caseSelectMode)(nil)
	_ mode.InputOverMinibuffer = (*caseSelectMode)(nil)
)

// --- Mode interface ---

func (m *caseSelectMode) Name() string             { return "CaseSelect" }
func (m *caseSelectMode) Keys() *keychord.RootNode { return m.root }
func (m *caseSelectMode) Draw(ctx context.Context) {}
func (m *caseSelectMode) CurrentMode() mode.Mode   { return m }

// WillEnter shows the usage in the echo line until the mode is left. The
// range itself was made by BeginCaseSelect before the mode was pushed.
func (m *caseSelectMode) WillEnter() {
	m.usage = gecore.Echo.Usage()
	gecore.Echo.SetUsage("CaseSelect", "F4:change case", "Del/C-d:delete", "other key:quit")
}

// WillExit runs for every way the mode is left: the range is not shown any
// more, the text and the kill buffer stay. The usage shown before comes back
// (the keys of the search form).
func (m *caseSelectMode) WillExit() {
	m.editor.EndCaseSelect()
	if len(m.usage) > 0 {
		gecore.Echo.SetUsage(m.usage...)
	} else {
		gecore.Echo.ClearUsage()
	}
}
