package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/utils"
)

// ESC x workspace-open: open a workspace that was opened before.
//
// The list (state.RecentWorkspaces) records every workspace file that was
// opened or chosen: loaded with --work, --default-work, "ge DIR" or ge-remote,
// opened from this list, or given a file (C-x C-w, workspace-save, the prompt
// at quit). A file that is renamed with its workspace keeps its entry under
// the new name. A workspace that is closed is recorded too, even one saved to
// the state directory (no file chosen), so that it can be opened again.
//
// The default workspace is always the first row, whether it has been saved
// or not. Enter on a row
//
//   - switches to the workspace when it is open;
//   - loads its file otherwise; a file that was deleted is removed from the
//     list (a file that cannot be read stays, with the error in the echo
//     line);
//   - for the default workspace that is neither open nor saved, makes a new
//     one.
//
// Delete removes the selected row from the list (not the file; the default
// workspace stays).

func init() {
	excommand.RegisterGlobal(&Command{
		CommandName:        "workspace-open",
		CommandDescription: "Open a workspace that was opened before (the default workspace is always listed)",
		Run: func(ctx context.Context, args []string) (bool, error) {
			startWorkspaceOpen()
			return true, nil
		},
	})

	workspace.OnFilePathChanged(recordWorkspaceHistory)
	workspace.OnClose(func(w *workspace.Workspace) { delete(historyPaths, w) })
}

// historyPaths is the file each open workspace was last recorded with, so
// that a file renamed with its workspace replaces its entry.
var historyPaths = map[*workspace.Workspace]string{}

// recordWorkspaceHistory records the file of w when it was chosen
// (workspace.PathDecided): the workspace was loaded from it or saved to it.
// The default workspace is not recorded: it is always listed. It is called by
// workspace.OnFilePathChanged.
func recordWorkspaceHistory(w *workspace.Workspace) {
	old := historyPaths[w]
	historyPaths[w] = w.FilePath
	if w.IsDefault() || !w.PathDecided() {
		return
	}
	if old != "" && !utils.IsSameFile(old, w.FilePath) {
		state.ReplaceRecentWorkspace(old, w.FilePath, w.Name)
		return
	}
	state.RecordRecentWorkspace(w.FilePath, w.Name)
}

// recordClosedWorkspace records the file of w, which was just saved and is
// being closed: a workspace saved to the state directory (no file chosen) can
// be opened again from the list too.
func recordClosedWorkspace(w *workspace.Workspace) {
	if w.IsDefault() || w.FilePath == "" {
		return
	}
	state.RecordRecentWorkspace(w.FilePath, w.Name)
}

// workspaceHistoryEntry is one row of the list.
type workspaceHistoryEntry struct {
	path      string // the .ge-workspace file
	name      string
	isDefault bool
	open      *workspace.Workspace // the open workspace of the file, or nil
}

// filterText is what the filter of the list matches: the name and the
// directory of the file.
func (e workspaceHistoryEntry) filterText(home string) string {
	return e.name + " " + displayDir(filepath.Dir(e.path), home)
}

// workspaceHistoryEntries returns the rows: the default workspace first, then
// the recorded files, the most recent first.
func workspaceHistoryEntries() []workspaceHistoryEntry {
	var entries []workspaceHistoryEntry
	def, _ := workspace.DefaultFilePath()

	defEntry := workspaceHistoryEntry{path: def, name: workspace.DefaultName, isDefault: true}
	for _, w := range workspace.All() {
		if w.IsDefault() {
			defEntry.open = w
			defEntry.name = w.Name // the renamed default workspace
			break
		}
	}
	entries = append(entries, defEntry)

	seen := map[string]bool{}
	for _, r := range state.RecentWorkspaces() {
		if r.Path == "" || seen[r.Path] || (def != "" && utils.IsSameFile(r.Path, def)) {
			continue
		}
		seen[r.Path] = true
		e := workspaceHistoryEntry{path: r.Path, name: r.Name}
		if w := findWorkspaceByFile(r.Path); w != nil {
			e.open = w
			e.name = w.Name
		}
		if e.name == "" {
			e.name = workspace.NameOfFile(r.Path)
		}
		entries = append(entries, e)
	}
	return entries
}

// workspaceHistoryLines formats the rows as "* name  directory": "*" marks a
// workspace that is open. Workspaces of the same name are told apart by the
// directory of their files.
func workspaceHistoryLines(entries []workspaceHistoryEntry, width int) []string {
	names := make([]string, len(entries))
	dirs := make([]string, len(entries))
	marks := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.name
		dirs[i] = filepath.Dir(e.path)
		marks[i] = "  "
		if e.open != nil {
			marks[i] = "* "
		}
	}
	return withStateMarks(marks, nameDirLines(names, dirs, width-stateMarkWidth))
}

// workspaceOpenUsage is what the echo line shows while the list is open.
func workspaceOpenUsage() []string {
	return []string{
		"Open workspace",
		"Up/Down:select", "Enter:open",
		"Delete:remove from the list",
		"C-g:quit",
	}
}

func startWorkspaceOpen() {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}
	pm := manager.NewPopupmenuManager()
	closeAll := func() {
		pm.Close()
		mb.Close()
	}
	home, _ := os.UserHomeDir()

	var shown []workspaceHistoryEntry
	updateItems := func() []string {
		bytes, _, _ := mb.GetBytes()
		filter := string(bytes)
		all := workspaceHistoryEntries()
		shown = shown[:0]
		for _, i := range utils.RankIndexes(len(all), 0, func(i int) int {
			return utils.MatchRank(all[i].filterText(home), filter)
		}) {
			shown = append(shown, all[i])
		}
		items := workspaceHistoryLines(shown, popupTextWidth())
		pm.SetItems(items)
		return items
	}

	bindPmKeymap := func(km *keychord.RootNode) {
		km.Bind("Enter").Do(func() {
			index, _ := pm.GetItem()
			if index < 0 || index >= len(shown) {
				return
			}
			e := shown[index]
			// A file that was deleted is removed from the list, which stays
			// open so that another row can be chosen.
			if removeDeletedWorkspaceEntry(e) {
				updateItems()
				return
			}
			closeAll()
			openWorkspaceEntry(e)
		})
		// Delete removes the selected row; with nothing listed it deletes a
		// character of the filter as usual.
		km.Bind("Delete").Do(func() {
			index, _ := pm.GetItem()
			if index < 0 || index >= len(shown) {
				mb.Editor().DeleteRune()
				return
			}
			e := shown[index]
			if e.isDefault {
				gecore.Echo.AddText("The default workspace is always listed")
				return
			}
			state.RemoveRecentWorkspace(e.path)
			updateItems()
		})
	}

	pm.Start(popupmenu.NewSession([]string{}, nil))
	mbSession := editorleaf.NewSession("Open workspace: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		pm.SetItems(updateItems()) // here, need first layout drawing.

		KeysetMinibufferCommon(km, miniEditor)
		bindPmKeymap(km)
	})
	mbSession.Usage = workspaceOpenUsage()
	mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
		updateItems()
	})
}

// openWorkspaceEntry opens the workspace of a row (see the top of this file).
func openWorkspaceEntry(e workspaceHistoryEntry) {
	if e.isDefault {
		openDefaultWorkspace()
		return
	}
	if w := findWorkspaceByFile(e.path); w != nil {
		switchToWorkspace(w)
		return
	}
	if removeDeletedWorkspaceEntry(e) {
		return
	}
	loadWorkspaceFile(e.path)
}

// removeDeletedWorkspaceEntry removes e from the list when its file was
// deleted, and reports it in the echo line. An open workspace, or the default
// workspace, is never removed.
func removeDeletedWorkspaceEntry(e workspaceHistoryEntry) bool {
	if e.isDefault || findWorkspaceByFile(e.path) != nil {
		return false
	}
	if _, err := os.Stat(e.path); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	state.RemoveRecentWorkspace(e.path)
	echoWorkspaceError(fmt.Sprintf("%s was deleted: removed from the list", displayWorkspacePath(e.path)))
	return true
}

// openDefaultWorkspace switches to the default workspace, loads its file, or
// makes a new one when it was never saved.
func openDefaultWorkspace() {
	for _, w := range workspace.All() {
		if w.IsDefault() {
			switchToWorkspace(w)
			return
		}
	}
	path, err := workspace.DefaultFilePath()
	if err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	if _, err := os.Stat(path); err == nil {
		loadWorkspaceFile(path)
		return
	} else if !errors.Is(err, os.ErrNotExist) {
		echoWorkspaceError(err.Error())
		return
	}

	// Never saved: a new default workspace, without directories (the
	// working directory stands for them, see workspace.ScopeDirectories).
	w, err := workspace.New(workspace.DefaultName, nil)
	if err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	// The default file first, so that the RootTree gets the scopes of the
	// default workspace (workspace.OnAttach).
	err = workspace.SetDefault(w)
	var rt *tree.RootTreeStruct
	if err == nil {
		rt, err = w.NewRootTree("main", tree.LeafTypes.GetDefaultLeafType())
	}
	if err != nil {
		_ = w.Close()
		w.DiscardInitialFile()
		echoWorkspaceError(err.Error())
		return
	}
	if err := workspace.Switch(workspace.Entry{Workspace: w, RootTree: rt}); err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	gecore.Echo.AddText("Workspace " + workspace.DisplayName(w) + " created")
}

// loadWorkspaceFile loads the workspace file path and shows it.
func loadWorkspaceFile(path string) {
	w, err := workspace.LoadFile(path)
	if err != nil {
		echoWorkspaceError(fmt.Sprintf("%s: %v", displayWorkspacePath(path), err))
		return
	}
	workspace.MarkSaved(w) // just read: not written until it changes
	gecore.Echo.AddText("Opened workspace " + workspace.DisplayName(w))
}

// switchToWorkspace shows the RootTree of w that was shown last.
func switchToWorkspace(w *workspace.Workspace) {
	rt := w.LastRootTree()
	if rt == nil {
		echoWorkspaceError("workspace " + workspace.DisplayName(w) + " has no RootTree")
		return
	}
	switchToEntry(workspace.Entry{Workspace: w, RootTree: rt})
}
