package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

func init() {
	// C-x p : Switch workspace / root tree
	rootKey.Bind("Ctrl+X", "p").Do(switchWorkspaceMenu)

	// F6 : the next RootTree of the current workspace
	rootKey.Bind("F6").Do(func() {
		e, ok := workspace.NextRootTree()
		if !ok {
			if w := workspace.Current(); w != nil {
				gecore.Echo.AddText("No other RootTree in workspace " + workspace.DisplayName(w))
			}
			return
		}
		switchToEntry(e)
	})
	// Alt+F6 : the next workspace, at the RootTree that was displayed last
	// in it
	rootKey.Bind("F5").Do(func() {
		e, ok := workspace.NextWorkspace()
		if !ok {
			gecore.Echo.AddText("No other workspace")
			return
		}
		switchToEntry(e)
	})
}

// switchToEntry displays e (F6, Alt+F6) and shows "workspace.roottree" in
// the echo line. (While the minibuffer is active its layer takes every key,
// so these keys do not get here.)
func switchToEntry(e workspace.Entry) {
	if err := workspace.Switch(e); err != nil {
		gecore.Echo.AddText(err.Error())
		return
	}
	gecore.Echo.AddText(workspace.QualifiedDisplayName(e.Workspace, e.RootTree))
}

// Switch menu:
//
// \tge      main
// \tgecore  main
// \tFilter:
//
// (workspace name and RootTree name in aligned columns; no title row,
// no numbers, no separator)
//
// Keys: C-n / Down, C-p / Up, Home, End, Enter (switch),
// Insert (create a RootTree in the selected workspace),
// Delete or Ctrl+D (delete the selected RootTree, after a y/n confirmation;
// with nothing listed they delete a character of the filter text),
// Alt+Insert (new workspace), Alt+Delete (save and close the workspace of the
// selected row, after a y/n confirmation; see closeWorkspace).
func switchWorkspaceMenu() {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}
	pm := manager.NewPopupmenuManager()

	var shown []workspace.Entry
	initialSelection := true

	closeMenu := func() {
		mb.Close()
		pm.Close()
	}

	lastFilter := ""
	updateItems := func(filter string) {
		items, entries := workspaceMenuItems(filter)
		shown = entries
		if p := pm.Popupmenu(); p != nil {
			index, _ := p.GetItem()
			if filter != lastFilter {
				// The best match is the first row: select it.
				lastFilter = filter
				index = 0
			}
			if initialSelection {
				initialSelection = false
				current := tree.CurrentRootTree()
				for i, entry := range entries {
					if entry.RootTree == current {
						index = i
						break
					}
				}
			}
			p.SetItems(items, index)
		}
	}

	bindPmKeymap := func(km *keychord.RootNode, p *manager.PopupmenuManagerStruct) {
		km.Bind("Alt+Insert").Do(func() {
			closeMenu()
			newWorkspacePrompt()
		})
		km.Bind("Alt+Delete").Do(func() {
			i, _ := p.GetItem()
			if i < 0 || i >= len(shown) {
				return
			}
			if len(workspace.All()) <= 1 {
				gecore.Echo.AddText("Cannot close the last workspace")
				return
			}
			w := shown[i].Workspace
			closeMenu()
			confirmCloseWorkspace(w)
		})

		km.Bind("Insert").Do(func() {
			i, _ := p.GetItem()
			if i < 0 || i >= len(shown) {
				return
			}
			w := shown[i].Workspace
			closeMenu()
			newRootTreePrompt(w)
		})
		// Delete and Ctrl+D delete the selected RootTree; with nothing listed
		// they delete a character of the filter as usual.
		deleteRootTree := func() {
			i, _ := p.GetItem()
			if i < 0 || i >= len(shown) {
				mb.Editor().DeleteRune()
				return
			}
			entry := shown[i]
			if len(entry.Workspace.RootTrees) <= 1 {
				gecore.Echo.AddText("Cannot delete the last RootTree in a workspace")
				return
			}
			closeMenu()
			confirmDeleteRootTree(entry)
		}
		km.Bind("Delete").Do(deleteRootTree)
		km.Bind("Ctrl+D").Do(deleteRootTree)
		km.Bind("Enter").Do(func() {
			i, _ := p.GetItem()
			if i < 0 || i >= len(shown) {
				return
			}
			entry := shown[i]
			closeMenu()
			if err := workspace.Switch(entry); err != nil {
				gecore.Echo.AddText(err.Error())
			}
		})
	}

	// bindPmKeymap is bound in the minibuffer keymap below.
	pmSession := popupmenu.NewSession([]string{}, nil)
	pm.Start(pmSession)

	mbSession := editorleaf.NewSession("Filter: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		updateItems("") // here, need first layout drawing.

		KeysetMinibufferCommon(km, miniEditor)
		bindPmKeymap(km, pm)
	})
	mbSession.Usage = workspaceMenuUsage()
	mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
		bytes, _, _ := mb.GetBytes()
		updateItems(string(bytes))
	})
}

// workspaceMenuUsage is what the echo line shows while the switch menu is
// open: the keys bound in switchWorkspaceMenu.
func workspaceMenuUsage() []string {
	return []string{
		"Workspace",
		"Up/Down:select", "Enter:switch",
		"Insert:new RootTree", "Delete/C-d:delete RootTree",
		"Alt-Insert:new workspace", "Alt-Delete:close workspace",
		"C-g:quit",
	}
}

// newRootTreePrompt asks for a RootTree name, then creates it in w and
// switches to it.
func newRootTreePrompt(w *workspace.Workspace) {
	askRootTreeName(w, "", false)
}

// askRootTreeName is newRootTreePrompt with the text to start from. A name
// that contains "." is refused with a message and asked for again (retry),
// starting from what was typed; C-g gives up.
func askRootTreeName(w *workspace.Workspace, initial string, retry bool) {
	mb := editorleaf.MinibufferManager()

	session := editorleaf.NewSession("New RootTree in "+workspace.DisplayName(w)+nameRetryNote(retry)+": ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			name := strings.TrimSpace(string(bytes))
			mb.Close()
			if err := createRootTree(w, name); nameRefused(err) {
				askRootTreeName(w, name, true)
			}
		})
	})
	// Nothing to update while typing, so no completion callback. (The menu
	// that opened this prompt has already been closed, and its callback
	// replaced by this nil.)
	mb.Start(session, nil)
	if initial != "" {
		mb.SetString(initial)
		mb.Editor().MoveCursorEndOfFile()
	}
}

// createRootTree creates a RootTree in w and switches to it. Errors are
// reported in the echo area and returned too, so that the prompt can ask
// again for a name that contains "." (errors.Is(err,
// workspace.ErrNameSeparator)).
func createRootTree(w *workspace.Workspace, name string) error {
	if name == "" || strings.ContainsAny(name, "\r\n") {
		err := errors.New("RootTree name must be a single non-empty line")
		gecore.Echo.AddText(err.Error())
		return err
	}
	rt, err := w.NewRootTree(name, tree.LeafTypes.GetDefaultLeafType())
	if err != nil {
		gecore.Echo.AddText("⚠" + err.Error()).WithStyle(theme.ColorEchoRed)
		return err
	}
	if err := workspace.Switch(workspace.Entry{Workspace: w, RootTree: rt}); err != nil {
		gecore.Echo.AddText(err.Error())
		return err
	}
	gecore.Echo.AddText("RootTree " + name + " created in workspace " + workspace.DisplayName(w))
	return nil
}

// confirmDeleteRootTree asks "[y/n]" in the minibuffer and deletes the
// selected RootTree on y.
// Any other key is ignored, like the other y/n prompts; C-g cancels.
func confirmDeleteRootTree(entry workspace.Entry) {
	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("Delete RootTree %q from workspace %q? [y/n]: ", entry.RootTree.Name, workspace.DisplayName(entry.Workspace))

	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, _ *editorleaf.Editorleaf) {
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			switch ev.Str() {
			case "y", "Y":
				mb.Close()
				deleteRootTree(entry)
			case "n", "N":
				mb.Close()
			}
			return "", keychord.DispatchExecuted
		})
	})
	mb.Start(session, nil)
}

// deleteRootTree removes rt from its workspace. If it is currently displayed,
// switch to another RootTree first. Workspaces must retain at least one tree.
func deleteRootTree(entry workspace.Entry) {
	w, rt := entry.Workspace, entry.RootTree
	if len(w.RootTrees) <= 1 {
		gecore.Echo.AddText("Cannot delete the last RootTree in a workspace")
		return
	}
	if tree.CurrentRootTree() == rt {
		var next *tree.RootTreeStruct
		for _, candidate := range w.RootTrees {
			if candidate != rt {
				next = candidate
				break
			}
		}
		if next == nil {
			for _, candidate := range tree.RootTrees {
				if candidate != rt {
					next = candidate
					break
				}
			}
		}
		if next == nil || workspace.Switch(workspace.Entry{Workspace: workspace.Of(next), RootTree: next}) != nil {
			gecore.Echo.AddText("Cannot switch away from the selected RootTree")
			return
		}
	}
	if err := w.RemoveRootTree(rt); err != nil {
		gecore.Echo.AddText("⚠" + err.Error()).WithStyle(theme.ColorEchoRed)
		return
	}
	gecore.Echo.AddText("RootTree " + rt.Name + " deleted from workspace " + workspace.DisplayName(w))
}

// workspaceMenuItems returns popup rows and the entries they represent.
func workspaceMenuItems(filter string) ([]string, []workspace.Entry) {
	all := workspace.Entries()
	// The display names ("a/ge" when two workspaces are named ge), made
	// once for the menu.
	names := map[*workspace.Workspace]string{}
	for _, e := range all {
		if _, ok := names[e.Workspace]; !ok {
			names[e.Workspace] = workspace.DisplayName(e.Workspace)
		}
	}
	entries := make([]workspace.Entry, 0, len(all))
	// "ws rt" and "rt" match by the words of the names (utils.MatchRank),
	// the better matches first; the order of the menu among them. The
	// folders of a display name match too.
	for _, i := range utils.RankIndexes(len(all), 0, func(i int) int {
		return utils.MatchRank(names[all[i].Workspace]+" "+all[i].RootTree.Name, filter)
	}) {
		entries = append(entries, all[i])
	}
	workspaces := make([]string, len(entries))
	rootTrees := make([]string, len(entries))
	for i, e := range entries {
		workspaces[i] = truncWorkspaceLabel(names[e.Workspace], workspaceMenuNameMax)
		rootTrees[i] = e.RootTree.Name
	}
	items := workspaceLines(workspaces, rootTrees, popupTextWidth())
	return items, entries
}

// newWorkspacePrompt asks for a workspace name in the minibuffer, then
// creates the workspace and switches to it.
func newWorkspacePrompt() {
	askWorkspaceName("", false)
}

// askWorkspaceName is newWorkspacePrompt with the text to start from. A name
// that contains "." is refused with a message and asked for again (retry),
// starting from what was typed; C-g gives up.
func askWorkspaceName(initial string, retry bool) {
	mb := editorleaf.MinibufferManager()

	session := editorleaf.NewSession("New workspace"+nameRetryNote(retry)+": ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			name := strings.TrimSpace(string(bytes))
			mb.Close()
			if err := createWorkspace(name); nameRefused(err) {
				askWorkspaceName(name, true)
			}
		})
	})
	// Nothing to update while typing, so no completion callback. (The menu
	// that opened this prompt has already been closed, and its callback
	// replaced by this nil.)
	mb.Start(session, nil)
	if initial != "" {
		mb.SetString(initial)
		mb.Editor().MoveCursorEndOfFile()
	}
}

// createWorkspace creates a workspace with one RootTree named "main" and
// switches to it. The workspace directory is the current directory.
// Errors are reported in the echo area and returned too, so that the prompt
// can ask again for a name that contains "." (errors.Is(err,
// workspace.ErrNameSeparator)).
func createWorkspace(name string) error {
	if name == "" || strings.ContainsAny(name, "\r\n") {
		err := errors.New("Workspace name must be a single non-empty line")
		gecore.Echo.AddText(err.Error())
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		gecore.Echo.AddText(err.Error())
		return err
	}

	w, err := workspace.New(name, []string{dir})
	if err != nil {
		gecore.Echo.AddText("⚠" + err.Error()).WithStyle(theme.ColorEchoRed)
		return err
	}
	rt, err := w.NewRootTree("main", tree.LeafTypes.GetDefaultLeafType())
	if err != nil {
		_ = w.Close() // roll back: nothing is displayed from it yet
		gecore.Echo.AddText(err.Error())
		return err
	}
	if err := workspace.Switch(workspace.Entry{Workspace: w, RootTree: rt}); err != nil {
		gecore.Echo.AddText(err.Error())
		return err
	}
	gecore.Echo.AddText("Workspace " + name + " created")
	return nil
}

// confirmCloseWorkspace asks "[y/n]" in the minibuffer and closes w on y
// (closeWorkspace). Any other key is ignored, like the other y/n prompts; C-g
// cancels.
func confirmCloseWorkspace(w *workspace.Workspace) {
	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("Close workspace %q (%d root tree(s))? [y/n]: ", workspace.DisplayName(w), len(w.RootTrees))

	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, _ *editorleaf.Editorleaf) {
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			switch ev.Str() {
			case "y", "Y":
				mb.Close()
				closeWorkspace(w)
			case "n", "N":
				mb.Close()
			}
			return "", keychord.DispatchExecuted
		})
	})
	mb.Start(session, nil)
}

// closeWorkspace saves w and closes it: its RootTrees are removed from
// tree.RootTrees and the workspace is unregistered. If one of its RootTrees
// is displayed, the first RootTree of another workspace is shown instead.
// Buffers stay open (editorleaf.BufferSets is shared). The file is kept, and
// ESC x workspace-open opens it again.
//
// Closing does not wait for the periodic save, which would lose what changed
// since. A workspace without a chosen file (workspace.NeedsFile) first asks
// for one, as when ge quits; empty input saves it to the state directory.
// When it cannot be saved it stays open.
func closeWorkspace(w *workspace.Workspace) {
	finish := func() {
		if !slices.Contains(workspace.All(), w) {
			return // closed meanwhile
		}
		if len(workspace.All()) <= 1 {
			gecore.Echo.AddText("Cannot close the last workspace")
			return
		}
		name := workspace.DisplayName(w)
		if err := w.Save(); err != nil {
			echoWorkspaceError(fmt.Sprintf("workspace %s not closed: %v", name, err))
			return
		}
		recordClosedWorkspace(w)
		if err := w.Close(); err != nil {
			gecore.Echo.AddText("⚠" + err.Error()).WithStyle(theme.ColorEchoRed)
			return
		}
		gecore.Echo.AddText("Workspace " + name + " closed (" + displayWorkspacePath(w.FilePath) + ")")
	}
	if w.NeedsFile() {
		promptWorkspaceFile(w, func(bool) { finish() })
		return
	}
	finish()
}
