package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
)

// startupWorkspaceName is the temporary name of the workspace created by
// workspace.InitDefault while workspace files are loaded: a loaded file may
// carry the same name ("default", or the directory name) and names are unique.
const startupWorkspaceName = "(startup)"

// restoreWorkspaces handles "--work FILE", "--default-work" and "ge DIR".
//
// initial is the workspace that workspace.InitDefault created. It is only
// replaced when at least one workspace file was loaded; otherwise ge starts as
// before and initial stays.
//
// Which workspace is the default workspace (saved to default.ge-workspace):
//   - the one restored by --default-work, if any;
//   - initial, when nothing was loaded and no directory was given
//     ("ge", "ge FILE"): a plain start;
//   - none when only --work files were loaded; the saved default workspace
//     is then left alone;
//   - none when a directory was given ("ge DIR") without --work and
//     --default-work. If DIR/<dirname>.ge-workspace exists, ge asks whether
//     to load it. When it does not exist, or the answer is no, initial stays
//     as it is, but its file is not decided (workspace.PathDecided is
//     false): ge asks for it when quitting, and the default workspace file
//     is left alone.
//
// Every workspace is saved to its own file by the periodic save, including
// the ones loaded with --work.
func restoreWorkspaces(initial *workspace.Workspace) {
	for _, msg := range gecore.ArgErrors {
		echoWorkspaceError(msg)
	}
	if initial == nil {
		return
	}
	if !gecore.DefaultWork && len(gecore.WorkFiles) == 0 {
		if len(gecore.WorkSpaces) == 0 {
			setDefaultWorkspace(initial)
			return
		}
		if path := dirWorkspaceFile(gecore.WorkSpaces[0]); path != "" {
			askLoadDirWorkspace(initial, path)
		}
		return
	}
	loadStartupWorkspaces(initial, gecore.DefaultWork, gecore.WorkFiles, true)
}

// dirWorkspacePath returns DIR/<name>.ge-workspace, the workspace file that
// "ge DIR" offers to load, whether it exists or not. <name> is the name of the
// workspace that "ge DIR" makes: the directory name made a valid name
// (workspace.SanitizeName; "a.a" is "a_a"). It returns "" for a directory
// without a usable name, such as "/".
func dirWorkspacePath(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	base := filepath.Base(abs)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return ""
	}
	return filepath.Join(abs, workspace.SanitizeName(base)+workspace.FileExt)
}

// dirWorkspaceFile returns dirWorkspacePath(dir) when that file exists, and
// "" otherwise.
func dirWorkspaceFile(dir string) string {
	path := dirWorkspacePath(dir)
	if path == "" {
		return ""
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return ""
	}
	return path
}

// askLoadDirWorkspace asks in the minibuffer whether to load path in place of
// initial. "n" (and C-g) keep initial, whose file stays undecided.
func askLoadDirWorkspace(initial *workspace.Workspace, path string) {
	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("Load workspace file %s? [y/n]: ", path)
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, _ *editorleaf.Editorleaf) {
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			switch ev.Str() {
			case "y", "Y":
				mb.Close()
				if slices.Contains(workspace.All(), initial) {
					loadStartupWorkspaces(initial, false, []string{path}, false)
				}
			case "n", "N":
				mb.Close()
			}
			return "", keychord.DispatchExecuted
		})
	})
	mb.Start(session, nil)
}

// loadStartupWorkspaces loads the default workspace (defaultWork) and the
// given workspace files, and replaces initial by them. When nothing could be
// loaded initial stays, and becomes the default workspace only when
// fallbackDefault is true.
func loadStartupWorkspaces(initial *workspace.Workspace, defaultWork bool, workFiles []string, fallbackDefault bool) {
	before := workspace.All()
	originalName := initial.Name
	if err := initial.Rename(startupWorkspaceName); err != nil {
		echoWorkspaceError(err.Error())
		if fallbackDefault {
			setDefaultWorkspace(initial)
		}
		return
	}

	// LoadFile displays the workspace it loaded (at the RootTree that was
	// current when the file was saved). Remember that RootTree right after
	// each load, because the next load displays another workspace.
	var (
		defaultLoaded *workspace.Workspace
		defaultRoot   *tree.RootTreeStruct // displayed RootTree of defaultLoaded
		shownRoot     *tree.RootTreeStruct // displayed RootTree of the first --work file
	)

	if defaultWork {
		path, err := workspace.DefaultFilePath()
		switch {
		case err != nil:
			echoWorkspaceError(err.Error())
		default:
			if _, statErr := os.Stat(path); statErr != nil {
				echoWorkspaceError("default workspace not found: " + path)
				break
			}
			if w, err := workspace.LoadFile(path); err != nil {
				echoWorkspaceError(err.Error())
			} else {
				defaultLoaded, defaultRoot = w, tree.CurrentRootTree()
			}
		}
	}

	for _, given := range workFiles {
		path := workspaceFilePath(given)
		_, err := workspace.LoadFile(path)
		if err != nil {
			echoWorkspaceError(fmt.Sprintf("%s: %v", path, err))
			continue
		}
		if shownRoot == nil { // the first --work file is the one displayed
			shownRoot = tree.CurrentRootTree()
		}
	}

	if defaultLoaded == nil && shownRoot == nil {
		// Nothing could be loaded: continue as before.
		if err := initial.Rename(originalName); err != nil {
			gelog.Error(err.Error())
		}
		if fallbackDefault {
			setDefaultWorkspace(initial)
		}
		return
	}
	if shownRoot == nil {
		shownRoot = defaultRoot
	}
	if shownRoot != tree.CurrentRootTree() {
		if err := workspace.Switch(workspace.Entry{Workspace: workspace.Of(shownRoot), RootTree: shownRoot}); err != nil {
			echoWorkspaceError(err.Error())
		}
	}

	if err := initial.Close(); err != nil {
		// The empty startup workspace stays in the menu; harmless.
		gelog.Error(err.Error())
	} else {
		// The periodic save may have written its initial file already (the
		// answer to "Load workspace file?" can come later): remove it.
		initial.DiscardInitialFile()
	}
	setDefaultWorkspace(defaultLoaded) // no-op when only --work files were loaded

	// Loaded workspaces were just read from their files: do not rewrite them
	// until they change.
	for _, w := range workspace.All() {
		if !slices.Contains(before, w) {
			workspace.MarkSaved(w)
		}
	}

	openCommandLineFile()

	// The "unnamed" buffer that the start up made (when no file was given) is
	// not shown by the restored layouts: do not keep it.
	editorleaf.ReleaseUnusedUnnamed()
}

// openCommandLineFile shows the first file given on the command line in the
// active editor. With a workspace file loaded, the buffers opened from the
// command line are not displayed by the restored layout.
func openCommandLineFile() {
	if len(gecore.Files) == 0 {
		return
	}
	at := tree.GetActiveTree()
	if at == nil {
		return
	}
	e, ok := at.GetLeaf().(*editorleaf.Editorleaf)
	if !ok {
		return
	}
	// The first command line file was shown by the startup leaf, which took
	// its start position ("+LINE[:COLUMN]"). Set it again for this leaf.
	if len(gecore.FilePositions) > 0 && gecore.FilePositions[0].Line > 0 && editorleaf.BufferSets != nil {
		pos := gecore.FilePositions[0]
		editorleaf.BufferSets.SetStartPosition(gecore.Files[0], pos.Line, pos.Col)
	}
	if _, err := e.OpenFile(gecore.Files[0]); err != nil {
		echoWorkspaceError(err.Error())
	}
}

// workspaceFilePath appends ".ge-workspace" to a name without it. A file that
// exists under the given name (and not with the extension) is used as is.
func workspaceFilePath(given string) string {
	path := workspace.EnsureExt(given)
	if path == given {
		return given
	}
	if _, err := os.Stat(path); err != nil {
		if _, err := os.Stat(given); err == nil {
			return given
		}
	}
	return path
}

// setDefaultWorkspace makes w the default workspace (workspace.SetDefault),
// which also gives it the name "default". When another workspace already
// has that name, w keeps its own and the echo area says so. Nothing is done
// for nil.
func setDefaultWorkspace(w *workspace.Workspace) {
	if w == nil {
		return
	}
	if err := workspace.SetDefault(w); err != nil {
		echoWorkspaceError(fmt.Sprintf("default workspace %s: %v", workspace.DisplayName(w), err))
	}
}

func echoWorkspaceError(msg string) {
	gelog.Error(msg)
	gecore.Echo.AddText("⚠" + msg).WithStyle(theme.ColorEchoRed)
}

// ----------------------------------------------------------------------
// Periodic save of all workspaces, and save on quit
// ----------------------------------------------------------------------

var workspaceSaver struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// startWorkspaceAutoSave starts a goroutine that, every interval, checks
// whether any workspace changed and writes the files of those that did. The
// check reads leaf state, so it runs with uiMu held; the file writes happen
// after uiMu was released so that a slow disk never delays key handling or
// drawing.
func startWorkspaceAutoSave(interval time.Duration) {
	s := &workspaceSaver
	s.stop = make(chan struct{})
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				saveWorkspacesIfChanged()
			case <-s.stop:
				return
			}
		}
	}()
}

// saveWorkspacesIfChanged is safe to call from any goroutine.
func saveWorkspacesIfChanged() {
	uiMu.Lock()
	saves, err := workspace.PrepareSaves()
	uiMu.Unlock()
	if err != nil {
		gelog.Error("workspace save", "err", err)
	}
	for _, save := range saves {
		if err := save.Write(); err != nil {
			gelog.Error("workspace save", "err", err)
		}
	}
}

// stopWorkspaceAutoSave stops the periodic save, waits for a running one to
// finish, and saves once more so that the state at quit is kept.
func stopWorkspaceAutoSave() {
	s := &workspaceSaver
	s.once.Do(func() {
		if s.stop != nil {
			close(s.stop)
			<-s.done
		}
	})
	saveWorkspacesIfChanged()
}
