package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
)

// ESC x recent-open: choose a recently opened file from a list and open it in
// the current pane.
//
// The list is the most recently opened file first (state.RecentFiles). Like
// the Mark list it is narrowed by a PathScope (FeatureRecent, set per
// workspace with workspace-set-scope) and by the text typed in the filter
// input; "|all", "|workspaces" and "|current" change the scope, which the
// list keeps for the workspace until ge quits (see mark_scope.go).

func init() {
	excommand.RegisterGlobal(&Command{
		CommandName: "recent-open",
		CommandDescription: "Open a recently opened file. In the filter: " +
			"|all |workspaces |current change the scope",
		Run: func(ctx context.Context, args []string) (bool, error) {
			editor := activeEditorleaf()
			if editor == nil {
				return true, fmt.Errorf("recent-open: the current leaf is not an editor")
			}
			startRecentOpen(editor)
			return true, nil
		},
	})
}

// activeEditorleaf returns the editor of the active pane, or nil.
func activeEditorleaf() *editorleaf.Editorleaf {
	t := tree.GetActiveTree()
	if t == nil {
		return nil
	}
	e, _ := t.GetLeaf().(*editorleaf.Editorleaf)
	return e
}

func startRecentOpen(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}

	// Files that are gone are left out of the list.
	var all []string
	for _, f := range state.RecentFiles() {
		if info, err := os.Stat(f.Path); err != nil || info.IsDir() {
			continue
		}
		all = append(all, f.Path)
	}
	if len(all) == 0 {
		gecore.Echo.AddText("No recent files")
		return
	}

	pm := manager.NewPopupmenuManager()
	closeAll := func() {
		pm.Close()
		mb.Close()
	}

	// PathScope of this list only (see listScope).
	scope := newListScope(pathscope.FeatureRecent, mb)

	// shown[i] is the path of the i-th row of the popup.
	var shown []string

	updateItems := func() []string {
		filter, typingCommand := scope.input()

		matcher := scope.Matcher()
		var inScopePaths []string
		for _, p := range all {
			// A file has no workspace ID: it is in the scope by its directory.
			if matcher != nil && !matcher.Match("", p) {
				continue
			}
			inScopePaths = append(inScopePaths, p)
		}
		inScope := len(inScopePaths)
		// The text is matched as in Alt+p (quickOpenMatchRank): with the
		// name of the file, and "dir/name" with the directories just above
		// it; the better matches first, the most recent first among them.
		shown = quickOpenFilterPaths(inScopePaths, filter, maxPickerRows)

		items := recentLines(shown, popupTextWidth())
		pm.SetItems(items)

		scope.showStatus(inScope, len(all), typingCommand)
		return items
	}

	bindPmKeymap := func(km *keychord.RootNode) {
		km.Bind("Tab").Do(func() {
			if !scope.tab() {
				mb.Editor().InsertTab()
			}
		})
		km.Bind("Enter").Do(func() {
			if scope.apply() {
				return
			}
			index, _ := pm.GetItem()
			if index < 0 || index >= len(shown) {
				return
			}
			path := shown[index]
			closeAll()

			result, err := editor.OpenFile(path)
			if err != nil {
				gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
				return
			}
			gecore.Echo.AddText(result.String())
		})
	}

	// The key map of the minibuffer is where the keys of the popup menu are
	// bound, as in the other lists.
	pm.Start(popupmenu.NewSession([]string{}, nil))

	mbSession := editorleaf.NewSession("Recent: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		pm.SetItems(updateItems()) // here, need first layout drawing.

		KeysetMinibufferCommon(km, miniEditor)
		bindPmKeymap(km)
	})
	mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
		updateItems()
	})
	// The minibuffer is active only now: show the scope in the echo line.
	updateItems()
}
