package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/mode"
	"github.com/ge-editor/gecore/modes"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
)

func KeysetEditorleafCommon(editorKey *keychord.RootNode, editor *editorleaf.Editorleaf) {

	editorKey.Bind("Ctrl+L").Do(func() {
		editor.Recenter()
		// overlay.OverlayManager().Draw()
		screen.Get().EventQ() <- tcell.NewEventResize(screen.Get().Size())
		gecore.Echo.AddText("")
	})

	editorKey.Bind("Ctrl+X", "Ctrl+X").Do(editor.SwapCursorAndMark)

	// Undo
	// tcell.KeyCtrlUnderscore:
	// tcell.KeyCtrlSlash:
	editorKey.Bind("Ctrl+_").Do(editor.Undo) // Ctrl+/

	// Redo Mode
	redoModeFactory := func() mode.Mode {
		return modes.NewRedoMode(modeManager, func(rmKey *keychord.RootNode, rm *modes.RedoMode) {
			rmKey.BindKeyEvent(func(ek tcell.EventKey) (string, keychord.KeyDispatchTransition) {
				if shouldCancelMode(ek) {
					gecore.Echo.AddText("Canceled")
					rm.ModeManager.Cancel()
					return "", keychord.DispatchExecuted
				}

				switch ek.Str() {
				case "/":
					if editor.IsRedoEmpty() {
						gecore.Echo.AddText("Nothing to redo. Press C-g to exit redo mode.")
						break
					}
					editor.Redo()
					gecore.Echo.AddText("Redo! Type / to repeat redo.")
				default:
					gecore.Echo.AddText("Redo mode: press / to redo, C-g to exit.")
				}
				return "", keychord.DispatchExecuted
			})
		})
	}
	editorKey.Bind("Ctrl+X", "/").Do(func() {
		modeManager.Push(redoModeFactory())
		gecore.Echo.AddText("(Type / to repeat redo)")
	})

	editorKey.Bind("End").Do(editor.MoveCursorEndOfLine)
	editorKey.Bind("Ctrl+E").Do(editor.MoveCursorEndOfLogicalLine)

	editorKey.Bind("Home").Do(editor.MoveCursorBeginningOfLine)
	editorKey.Bind("Ctrl+A").Do(editor.MoveCursorBeginningOfLogicalLine)

	editorKey.Bind("Esc", "<").Do(editor.MoveCursorBeginningOfFile)
	editorKey.Bind("Esc", ">").Do(editor.MoveCursorEndOfFile)

	editorKey.Bind("Ctrl+V").Do(editor.MoveViewHalfForward)
	editorKey.Bind("PgDn").Do(editor.MoveViewHalfForward)

	editorKey.Bind("Alt+v").Do(editor.MoveViewHalfBackward)
	editorKey.Bind("PgUp").Do(editor.MoveViewHalfBackward)

	editorKey.Bind("Ctrl+W").Do(editor.KillRegion)
	editorKey.Bind("Ctrl+Y").Do(editor.Yank)

	editorKey.Bind("Tab").Do(editor.InsertTab)
	editorKey.Bind("Ctrl+K").Do(editor.KillLine)

	// May be localized
	// unix-line-discard
	// backward-kill-line
	editorKey.Bind("Ctrl+U").Do(editor.BackwardKillLine)

	editorKey.Bind("Alt+g").Do(func() {
		mbManager := editorleaf.MinibufferManager()
		if mbManager.IsActive() {
			return
		}

		mbSession := editorleaf.NewSession(fmt.Sprintf("Goto line (1-%d): ", editor.RowsLength()),
			func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
				// 最初にデフォルトキーをマッピングする
				KeysetMinibufferCommon(km, miniEditor)

				// このセッション専用のキーをマッピングする
				km.Bind("Enter").Do(func() {
					bytes, _, _ := mbManager.GetBytes()
					text := string(bytes)
					i, err := strconv.Atoi(text)
					if err != nil {
						gelog.Error(err.Error())
					}
					editor.MoveCursorGoToLine(i)
					mbManager.Close()
				})
			})

		mbManager.Start(mbSession, nil)
	})

	// Common key?
	editorKey.Bind("Ctrl+@").Do(editor.SetMarkAtCursor) // Ctrl+Space
	// editorKey.Bind("Alt+Space").Do(editor.SetMarkAtCursor) // Open Window Manager Menu

	editorKey.Bind("Ctrl+X", "i").Do(editor.YankFromClipboard)
	editorKey.Bind("Ctrl+X", "=").Do(editor.CharInfo)

	editorKey.Bind("Ctrl+X", "I").Do(func() {
		// Should localization
		editor.InsertString(time.Now().Format("2006-01-02 Mon 15:04:05"))
	})

	editorKey.Bind("Esc", "w").Do(editor.CopyRegion)
	editorKey.Bind("Alt+w").Do(editor.CopyRegion)

	editorKey.Bind("Ctrl+F").Do(editor.MoveCursorForward)
	editorKey.Bind("Right").Do(editor.MoveCursorForward)

	editorKey.Bind("Ctrl+B").Do(editor.MoveCursorBackward)
	editorKey.Bind("Left").Do(editor.MoveCursorBackward)

	editorKey.Bind("Shift+Right").Do(editor.MoveCursorNextWord)
	editorKey.Bind("Shift+Left").Do(editor.MoveCursorPreviousWord)

	editorKey.Bind("Ctrl+N").Do(editor.MoveCursorNextLine)
	editorKey.Bind("Down").Do(editor.MoveCursorNextLine)

	editorKey.Bind("Ctrl+P").Do(editor.MoveCursorPrevLine)
	editorKey.Bind("Up").Do(editor.MoveCursorPrevLine)

	editorKey.Bind("Ctrl+J").Do(func() { // "Ctrl+\\"
		// editor.Autoindent()
		editor.InsertRune('\n')
		// editor.InsertString("\n")
	})

	// Backspace
	editorKey.Bind("Ctrl+H").Do(editor.DeleteRuneBackward)
	editorKey.Bind("Backspace").Do(editor.DeleteRuneBackward)

	editorKey.Bind("Delete").Do(editor.DeleteRune)
	editorKey.Bind("Ctrl+d").Do(editor.DeleteRune)

	// Delete what Shift+Left / Shift+Right would move the cursor over
	editorKey.Bind("Shift+Backspace").Do(editor.DeleteWordBackward)
	// Many terminals send Shift+Backspace as plain Backspace; Alt+Backspace
	// (ESC DEL) always arrives.
	editorKey.Bind("Alt+Backspace").Do(editor.DeleteWordBackward)
	editorKey.Bind("Shift+Delete").Do(editor.DeleteWordForward)
	editorKey.Bind("Alt+Delete").Do(editor.DeleteWordForward)

	// Indent / outdent the lines between the cursor and the mark
	editorKey.Bind("Ctrl+X", ">").Do(editor.IndentRegion)
	editorKey.Bind("Ctrl+X", "<").Do(editor.OutdentRegion)

	// Case select mode: select the word around the cursor (Alt+F4: the text
	// from the last mark, when it is near), then F4 changes its case.
	editorKey.Bind("F4").Do(func() { startCaseSelect(editor, false) })
	editorKey.Bind("Alt+F4").Do(func() { startCaseSelect(editor, true) })

	// Matching bracket, comment the region, open the URL at the cursor.
	editorKey.Bind("Alt+]").Do(editor.GotoMatchingBracket)
	editorKey.Bind("Alt+;").Do(editor.ToggleCommentRegion)
	editorKey.Bind("Alt+o").Do(editor.OpenURL)

	// LSP
	// [F6]
	// editorKey.Bind("F2").Do(editor.LspGotoDefinition) // rename
	editorKey.Bind("F12").Do(editor.LspGotoDefinition)
}
