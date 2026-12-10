package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/utils"
)

// promptWorkspaceFile asks for the file of w in the minibuffer, like
// C-x C-w does for a buffer. ".ge-workspace" is appended when the name does
// not end with it.
//
// The input starts with the suggested file (suggestedWorkspaceFile): the file
// that "ge DIR" loads for the first directory of w. Enter saves there; the
// suggestion can be edited, or removed with C-u (the cursor is at its end).
//
// done(true) is called when the file of w was set. done(false) is called when
// the input was empty (w is then treated like a workspace without a file: it
// is saved to the state directory) or when the file could not be used.
// Call it only when the minibuffer is not active.
func promptWorkspaceFile(w *workspace.Workspace, done func(chosen bool)) {
	promptWorkspaceFileWith(w, suggestedWorkspaceFile(w), done)
}

// promptWorkspaceFileWith is promptWorkspaceFile with initial as the first
// content of the input ("" for none).
func promptWorkspaceFileWith(w *workspace.Workspace, initial string, done func(chosen bool)) {
	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("File to save workspace %s in (empty: state directory): ", w.Name)
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			path := strings.TrimSpace(string(bytes))
			mb.Close()
			if path == "" {
				done(false)
				return
			}
			chooseWorkspaceFile(w, path, true, done)
		})
	})
	mb.Start(session, nil)
	if initial != "" {
		mb.SetStringAtEnd(initial)
	}
}

// suggestedWorkspaceFile returns the file suggested for w: the file that
// "ge DIR" loads (dirWorkspacePath) for the first directory of w, so that a
// workspace saved there is found again by "ge DIR". It is shown relative to
// the working directory when it is under it. It returns "" when w has no
// directory (a workspace created from the menu).
func suggestedWorkspaceFile(w *workspace.Workspace) string {
	if w == nil || len(w.Directories) == 0 {
		return ""
	}
	path := dirWorkspacePath(w.Directories[0])
	if path == "" {
		return ""
	}
	return displayWorkspacePath(path)
}

// displayWorkspacePath returns abs relative to the working directory
// ("./name.ge-workspace", "sub/name.ge-workspace") when it is under it, and
// abs otherwise. chooseWorkspaceFile resolves it against the same directory.
func displayWorkspacePath(abs string) string {
	wd, err := os.Getwd()
	if err != nil {
		return abs
	}
	rel, err := filepath.Rel(wd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return abs
	}
	if !strings.Contains(rel, string(filepath.Separator)) {
		return "." + string(filepath.Separator) + rel
	}
	return rel
}

// chooseWorkspaceFile sets the file of w to path (see workspace.SetFile). When
// the file already exists it asks before overwriting; on "n" it asks for
// another file again when reprompt is true (with path as the input), and
// gives up otherwise.
func chooseWorkspaceFile(w *workspace.Workspace, path string, reprompt bool, done func(chosen bool)) {
	abs, err := filepath.Abs(workspace.EnsureExt(path))
	if err != nil {
		echoWorkspaceError(err.Error())
		done(false)
		return
	}
	apply := func() {
		if err := w.SetFile(abs); err != nil {
			echoWorkspaceError(err.Error())
			done(false)
			return
		}
		done(true)
	}
	if abs == w.FilePath || !utils.ExistsFile(abs) {
		apply()
		return
	}

	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("%s already exists. Overwrite? [y/n]: ", filepath.Base(abs))
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, _ *editorleaf.Editorleaf) {
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			switch ev.Str() {
			case "y", "Y":
				mb.Close()
				apply()
			case "n", "N":
				mb.Close()
				if reprompt {
					promptWorkspaceFileWith(w, path, done)
				} else {
					done(false)
				}
			}
			return "", keychord.DispatchExecuted
		})
	})
	mb.Start(session, nil)
}
