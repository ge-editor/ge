package main

import (
	"context"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/mode"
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
type caseSelectMode struct {
	editor *editorleaf.Editorleaf
	root   *keychord.RootNode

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
	return m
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
		return "", keychord.DispatchExecuted

	case m.deleteHit:
		m.deleteHit = false
		m.editor.DeleteCaseSelect()
		modeManager.Cancel() // WillExit ends the selection
		return "", keychord.DispatchExecuted
	}
	return "", keychord.DispatchNotFound
}

// PassThrough implements mode.PassThrough: every key but F4, Delete and C-d
// leaves the mode and is handled as if the mode had not been there. That
// includes Alt+F4, which then selects again from the mark.
func (m *caseSelectMode) PassThrough(ev tcell.EventKey) bool {
	m.deleteHit = false
	m.deleteKeys.Dispatch(ev)
	m.deleteKeys.Reset()
	return !isPlainF4(ev) && !m.deleteHit
}

var _ mode.PassThrough = (*caseSelectMode)(nil)

// --- Mode interface ---

func (m *caseSelectMode) Name() string             { return "CaseSelect" }
func (m *caseSelectMode) Keys() *keychord.RootNode { return m.root }
func (m *caseSelectMode) Draw(ctx context.Context) {}
func (m *caseSelectMode) CurrentMode() mode.Mode   { return m }

// WillEnter shows the usage in the echo line until the mode is left. The
// range itself was made by BeginCaseSelect before the mode was pushed.
func (m *caseSelectMode) WillEnter() {
	gecore.Echo.SetUsage("CaseSelect", "F4:change case", "Del/C-d:delete", "other key:quit")
}

// WillExit runs for every way the mode is left: the range is not shown any
// more, the text and the kill buffer stay.
func (m *caseSelectMode) WillExit() {
	m.editor.EndCaseSelect()
	gecore.Echo.ClearUsage()
}
