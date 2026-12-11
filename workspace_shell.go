package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/workspace"
)

// openWorkspaceShell (F8) opens an interactive shell, the way ESC x shell
// (Alt+z) does, in the directory of the current workspace (workspaceShellDir).
// `exit` returns to ge. The leaf that has the focus does not matter.
//
// Ctrl+Z is not this: it stops ge (job control) as before.
func openWorkspaceShell() {
	dir, err := workspaceShellDir(workspace.Current())
	if err != nil {
		gecore.Echo.AddText(err.Error())
		return
	}
	if err := editorleaf.RunInteractiveShell(context.Background(), dir); err != nil {
		gecore.Echo.AddText(err.Error())
	}
}

// workspaceShellDir returns the directory F8 opens the shell in for w (the
// workspace of the RootTree being displayed):
//
//   - w needs a file (workspace.NeedsFile: its file is not decided, or it is
//     the renamed default workspace): the directory of the file suggested for
//     it (suggestedWorkspacePath). "ge ." in a.a/ is ./a.a; a workspace from
//     the menu and the renamed default workspace are the working directory.
//   - its file is decided: the directory of its .ge-workspace file. For the
//     default workspace that is the state directory (~/.local/state/ge).
//   - otherwise (no workspace, no suggestion, or a directory that does not
//     exist): the directory of the initial workspace files,
//     workspace.InitialDir (~/.local/state/ge/workspaces), made when missing.
func workspaceShellDir(w *workspace.Workspace) (string, error) {
	if dir := workspaceShellBaseDir(w); dir != "" && workspaceShellDirExists(dir) {
		return dir, nil
	}
	dir, err := workspace.InitialDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// workspaceShellBaseDir is the first two rules of workspaceShellDir. It returns "" when
// neither gives a directory.
func workspaceShellBaseDir(w *workspace.Workspace) string {
	switch {
	case w == nil:
		return ""
	case w.NeedsFile():
		if path := suggestedWorkspacePath(w); path != "" {
			return filepath.Dir(path)
		}
		return ""
	case w.FilePath != "":
		if abs, err := filepath.Abs(w.FilePath); err == nil {
			return filepath.Dir(abs)
		}
	}
	return ""
}

func workspaceShellDirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
