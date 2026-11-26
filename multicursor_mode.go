package main

import (
	"context"
	"fmt"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/mode"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/keychord"
)

// multiCursorMode is the key handling of the multicursor mode (the state and
// the drawing are in editorleaf/multicursor.go).
//
//	Space   set / unset a cursor at the real cursor (defining phase)
//	Enter   finish the definition: only the multicursors are shown, the real
//	        cursor is hidden (defining phase). Afterwards Enter is a line
//	        break at every cursor, as usual.
//	C-g     leave the mode and discard the cursors (the universal cancel)
//
// While defining, every other key goes to the editor, so the real cursor can
// be moved with the usual keys.
//
// When finished, the keys of the mode (bindFinishedKeys) are the usual
// editing commands run at every cursor (Editorleaf.EditAtMultiCursors), and
// the cursor movement keys that move the cursors. The other keys do nothing.
type multiCursorMode struct {
	editor *editorleaf.Editorleaf
	root   *keychord.RootNode
}

func newMultiCursorMode(editor *editorleaf.Editorleaf) *multiCursorMode {
	m := &multiCursorMode{
		editor: editor,
		root:   keychord.NewRootNode(),
	}
	m.root.BindKeyEvent(m.handleKey)
	m.bindFinishedKeys()
	return m
}

// bindFinishedKeys binds the keys that work in the finished phase, like the
// keys of a popupmenu: a key, and the method of the editor it calls. The
// editing ones are the very commands of the editor (see keyset_editorleaf*.go)
// wrapped to run at every cursor. They are reached only when handleKey did
// not take the key (it lets the keys of the defining phase go to the editor,
// which executes them first).
func (m *multiCursorMode) bindFinishedKeys() {
	ed := m.editor
	finished := func(f func()) func() {
		return func() {
			if ed.IsMultiCursorFinished() {
				f()
			}
		}
	}
	edit := func(f func()) func() {
		return finished(func() { ed.EditAtMultiCursors(f) })
	}
	move := func(dir editorleaf.MultiCursorDirection) func() {
		return finished(func() { ed.MultiCursorMove(dir) })
	}

	// Cursor movement: the movement commands of the editor look at the
	// layout of the screen, which a cursor out of the view does not have.
	m.root.Bind("Left").Do(move(editorleaf.MultiCursorLeft))
	m.root.Bind("Ctrl+B").Do(move(editorleaf.MultiCursorLeft))
	m.root.Bind("Right").Do(move(editorleaf.MultiCursorRight))
	m.root.Bind("Ctrl+F").Do(move(editorleaf.MultiCursorRight))
	m.root.Bind("Up").Do(move(editorleaf.MultiCursorUp))
	m.root.Bind("Ctrl+P").Do(move(editorleaf.MultiCursorUp))
	m.root.Bind("Down").Do(move(editorleaf.MultiCursorDown))
	m.root.Bind("Ctrl+N").Do(move(editorleaf.MultiCursorDown))
	m.root.Bind("Home").Do(move(editorleaf.MultiCursorHome))
	m.root.Bind("Ctrl+A").Do(move(editorleaf.MultiCursorHome))
	m.root.Bind("End").Do(move(editorleaf.MultiCursorEnd))
	m.root.Bind("Ctrl+E").Do(move(editorleaf.MultiCursorEnd))

	// Editing: the commands of the editor.
	m.root.Bind("Enter").Do(edit(ed.Autoindent))
	m.root.Bind("Backspace").Do(edit(ed.DeleteRuneBackward))
	m.root.Bind("Ctrl+H").Do(edit(ed.DeleteRuneBackward))
	m.root.Bind("Ctrl+J").Do(edit(func() { ed.InsertRune('\n') }))
	m.root.Bind("Ctrl+U").Do(edit(ed.BackwardKillLine))
	m.root.Bind("Delete").Do(edit(ed.DeleteRune))
	m.root.Bind("Ctrl+D").Do(edit(ed.DeleteRune))
	m.root.Bind("Ctrl+K").Do(edit(ed.KillLine))
	m.root.Bind("Ctrl+Y").Do(edit(ed.Yank))
	m.root.Bind("Tab").Do(finished(ed.MultiCursorInsertTab))
}

func (m *multiCursorMode) Name() string             { return "MultiCursor" }
func (m *multiCursorMode) Keys() *keychord.RootNode { return m.root }

// WillEnter also runs when the mode is returned to (the mode above it was
// left), so the usage is set again from the phase the mode is in.
func (m *multiCursorMode) WillEnter() {
	m.editor.BeginMultiCursor()
	m.showUsage()
}

// WillExit runs for C-g and for every other way the mode is left. The
// cursors are discarded.
func (m *multiCursorMode) WillExit() {
	m.editor.EndMultiCursor()
	gecore.Echo.ClearUsage()
}

// showUsage shows the phase of the mode and the keys of that phase in the
// echo line, until the mode is left.
func (m *multiCursorMode) showUsage() {
	gecore.Echo.SetUsage(multiCursorUsage(m.editor.IsMultiCursorFinished())...)
}

func multiCursorUsage(finished bool) []string {
	if finished {
		return []string{
			"MultiCursor: finished",
			"type:edit at all cursors", "arrows:move cursors",
			"C-g:quit",
		}
	}
	return []string{
		"MultiCursor: defining",
		"Space:set/unset", "Enter:finish",
		"C-g:quit",
	}
}
func (m *multiCursorMode) Draw(ctx context.Context) {}
func (m *multiCursorMode) CurrentMode() mode.Mode   { return m }

func (m *multiCursorMode) handleKey(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
	plain := ev.Modifiers() == tcell.ModNone

	switch {
	case plain && ev.Key() == tcell.KeyEnter && !m.editor.IsMultiCursorFinished():
		m.editor.FinishMultiCursor()
		m.showUsage() // Enter may have finished the definition
		return "", keychord.DispatchExecuted

	case m.editor.IsMultiCursorFinished():
		// Typed characters (Space too) are inserted at every cursor. The
		// other keys are the ones bound in bindFinishedKeys.
		if plain && ev.Key() == tcell.KeyRune && ev.Str() != "" {
			str := ev.Str()
			m.editor.EditAtMultiCursors(func() { m.editor.InsertString(str) })
			return "", keychord.DispatchExecuted
		}
		return "", keychord.DispatchNotFound

	case plain && ev.Key() == tcell.KeyRune && ev.Str() == " ":
		m.editor.ToggleMultiCursor()
		return "", keychord.DispatchExecuted
	}

	// The real cursor is moved with the usual keys.
	status, res := m.editor.DispatchKey(ev)
	return status, res
}

// --- ESC x multiple-cursors ----------------------------------------------

type multiCursorCommand struct{}

func (multiCursorCommand) Name() string { return "multiple-cursors" }

// func (multiCursorCommand) Aliases() []string { return []string{"multiple-cursors"} }
func (multiCursorCommand) Description() string {
	return "Define multiple cursors (Space: set/unset, Enter: finish, C-g: quit)."
}

func (multiCursorCommand) Execute(ctx context.Context, args []string) (bool, error) {
	active := tree.GetActiveTree()
	if active == nil {
		return true, fmt.Errorf("multicursor: there is no active window")
	}
	editor, ok := active.GetLeaf().(*editorleaf.Editorleaf)
	if !ok {
		return true, fmt.Errorf("multicursor: the current window is not an editor")
	}
	if modeManager.IsInMode() {
		return true, fmt.Errorf("multicursor: another mode is active (C-g leaves it)")
	}

	modeManager.Push(newMultiCursorMode(editor))
	return true, nil
}

func init() {
	excommand.RegisterGlobal(multiCursorCommand{})
}
