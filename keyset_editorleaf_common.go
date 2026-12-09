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
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
)

func KeysetEditorleafCommon(editorKey *keychord.RootNode, editor *editorleaf.Editorleaf) {

	editorKey.Bind("Ctrl+L").Do(func() {
		editor.Recenter()
		// overlay.OverlayManager().Draw()
		screen.Get().Post(tcell.NewEventResize(screen.Get().Size()))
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

	// The embedded contents (images): the display of this view (inline or
	// source), and the scale of the image at the cursor.
	editorKey.Bind("Ctrl+C", "v").Do(editor.ToggleEmbedDisplay)
	editorKey.Bind("Ctrl+C", ".").Do(editor.EmbedZoomIn)
	editorKey.Bind("Ctrl+C", ",").Do(editor.EmbedZoomOut)
	editorKey.Bind("Ctrl+C", "/").Do(editor.EmbedZoomReset)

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

	// F1: lsp-hover, the documentation of the symbol at the cursor. The
	// minibuffer shows it (see showHoverInMinibuffer); so it does for ESC x
	// On an image, the details of the image instead (ESC x embed-info).
	editorKey.Bind("F1").Do(editor.InfoAtCursor)
	// F2: ask for the new name, then lsp-rename-symbol
	editorKey.Bind("F2").Do(func() { promptLspRename(editor) })
	// F3: ESC x lsp-completion, complete the identifier at the cursor, chosen
	// from the list of the language server.
	editorKey.Bind("F3").Do(func() { runExCommand(editor, "lsp-completion") })
	// F5 and Alt+z: ESC x shell, an interactive shell in the directory of the
	// file. (C-z is the suspend of ge itself, in keyset.go.)
	editorKey.Bind("F5").Do(func() { runExCommand(editor, "shell") })
	editorKey.Bind("Alt+z").Do(func() { runExCommand(editor, "shell") })
	// F6 Cycle through views
	// F12
	editorKey.Bind("F12").Do(editor.LspGotoDefinition)
}

func init() {
	editorleaf.SetHoverViewer(showHoverInMinibuffer)
}

// showHoverInMinibuffer is the hover viewer (F1, ESC x lsp-hover, ESC x
// info): it shows the documentation in the minibuffer, which has room for
// several rows, as a viewer: the text cannot be changed. Enter and F1 close it
// (C-g does too, as for every minibuffer). C-SPC sets a mark of the viewer and
// M-w copies the region to the kill buffer: the mark is not one of the
// editor's marks, it is not saved and ends with the viewer.
func showHoverInMinibuffer(text string) {
	mb := editorleaf.MinibufferManager()

	session := editorleaf.NewSession("", func(km *keychord.RootNode, ed *editorleaf.Editorleaf) {
		view := keychord.NewRootNode()
		closeViewer := func() { mb.Close() }
		mark := editorleaf.NewViewerMark(ed)

		view.Bind("Ctrl+@").Do(mark.Toggle) // Ctrl+Space
		view.Bind("Esc", "w").Do(mark.Copy)
		view.Bind("Alt+w").Do(mark.Copy)

		for _, k := range []string{"Enter", "F1"} {
			view.Bind(k).Do(closeViewer)
		}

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
		view.Bind("Esc", "<").Do(ed.MoveCursorBeginningOfFile)
		view.Bind("Esc", ">").Do(ed.MoveCursorEndOfFile)
		view.Bind("Alt+o").Do(ed.OpenURL)

		// The viewer's keys are found here, ahead of the editor, which would
		// type what no key is bound to. Whatever they do not know is taken and
		// dropped (and so is the half of a key sequence that does not finish).
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			s, res := viewerDispatch(view, ev)
			mark.Refresh() // the region follows the cursor
			return s, res
		})
	})
	session.Usage = []string{"Hover", "Enter/F1/C-g:close", "C-v/M-v:scroll", "C-SPC:mark", "M-w:copy", "M-o:open URL"}

	mb.Start(session, nil)
	mb.SetString(text)
	mb.Editor().MoveCursorBeginningOfFile()

	// The height of the minibuffer follows the number of rows of the text.
	overlay.OverlayManager().Layout(screen.Get().Rect)
}

// viewerDispatch gives ev to view, the keymap of a read-only viewer in the
// minibuffer, for its BindKeyEvent: what view does not know is taken and
// dropped (nothing is typed into the viewer's text). A key that starts a
// sequence of view (the Esc of Esc w, Esc <) is returned as a prefix: the key
// layers then wait for the next key, instead of resetting every keymap
// (ResetAllRootNodes after an executed key), view's sequence with them.
func viewerDispatch(view *keychord.RootNode, ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
	s, res := view.Dispatch(ev)
	if res == keychord.DispatchPrefix {
		return s, keychord.DispatchPrefix
	}
	return "", keychord.DispatchExecuted
}
