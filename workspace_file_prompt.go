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
// The input starts with the suggested file (suggestedWorkspaceFile), named
// after the workspace. Enter saves there; the suggestion can be edited, or
// removed with C-u (the cursor is at its end).
//
// done(true) is called when the file of w was set. done(false) is called when
// the input was empty or when the file could not be used. On empty input w is
// treated like a workspace without a file (it is saved to the state
// directory); the renamed default workspace (workspace.RenamedDefault) gets
// its name "default" back instead and stays in default.ge-workspace.
// Call it only when the minibuffer is not active.
func promptWorkspaceFile(w *workspace.Workspace, done func(chosen bool)) {
	promptWorkspaceFileWith(w, suggestedWorkspaceFile(w), done)
}

// promptWorkspaceFileWith is promptWorkspaceFile with initial as the first
// content of the input ("" for none).
func promptWorkspaceFileWith(w *workspace.Workspace, initial string, done func(chosen bool)) {
	mb := editorleaf.MinibufferManager()
	emptyNote := "state directory"
	if w.RenamedDefault() {
		emptyNote = "keep as default"
	}
	prompt := fmt.Sprintf("File to save workspace %s in (empty: %s): ", workspace.DisplayName(w), emptyNote)
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			path := strings.TrimSpace(string(bytes))
			mb.Close()
			if path == "" {
				keepAsDefault(w)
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

// keepAsDefault gives the renamed default workspace its name "default" back
// (the empty answer to the file prompt): it stays the default workspace, in
// default.ge-workspace. Other workspaces are left alone.
func keepAsDefault(w *workspace.Workspace) {
	if !w.RenamedDefault() {
		return
	}
	if err := w.Rename(workspace.DefaultName); err != nil {
		echoWorkspaceError(err.Error())
	}
}

// suggestedWorkspaceFile returns the file suggested for w
// (suggestedWorkspacePath), shown relative to the working directory when it
// is under it. It returns "" when there is none.
func suggestedWorkspaceFile(w *workspace.Workspace) string {
	path := suggestedWorkspacePath(w)
	if path == "" {
		return ""
	}
	return displayWorkspacePath(path)
}

// suggestedWorkspacePath returns the absolute file suggested for w,
// <dir>/<workspace name>.ge-workspace, where dir is
//
//   - the first directory of w ("ge DIR": DIR; "ge ." in a.a/ suggests
//     ./a_a.ge-workspace, which "ge DIR" finds again while the name is not
//     changed, see dirWorkspacePath);
//   - the working directory for a workspace without directories (created
//     from the menu) and for the renamed default workspace.
//
// After a rename the new name is used. It returns "" for nil, or when the
// working directory is not known.
func suggestedWorkspacePath(w *workspace.Workspace) string {
	if w == nil {
		return ""
	}
	var dir string
	if len(w.Directories) > 0 && !w.IsDefault() {
		dir = w.Directories[0]
	} else {
		wd, err := os.Getwd()
		if err != nil {
			return ""
		}
		dir = wd
	}
	abs, err := filepath.Abs(filepath.Join(dir, w.Name+workspace.FileExt))
	if err != nil {
		return ""
	}
	return abs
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
