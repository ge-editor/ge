package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// ESC x recent-open: choose a recently opened file from a list and open it in
// the current pane.
//
// The list is the most recently opened file first (state.RecentFiles). Like
// the Mark list it is narrowed by a PathScope (FeatureRecent, set per
// workspace with workspace-set-scope) and by the text typed in the filter
// input; "|all", "|workspaces" and "|current" change the scope of this list
// only (see mark_scope.go).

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

	// PathScope of this list only: it starts from the setting of the
	// workspace and is dropped when the list closes.
	var scope *pathscope.Session
	if w := workspace.Current(); w != nil {
		scope = w.NewSession(pathscope.FeatureRecent)
	} else {
		scope = pathscope.NewSession(pathscope.All, nil)
	}
	notice := "" // the error of a scope command, shown once in the echo line

	// shown[i] is the path of the i-th row of the popup.
	var shown []string

	updateItems := func() []string {
		bytes, _, _ := mb.GetBytes()
		filter, _, typingCommand := parseMarkInput(string(bytes))

		matcher := scope.Matcher()
		shown = shown[:0]
		inScope := 0
		for _, p := range all {
			// A file has no workspace ID: it is in the scope by its directory.
			if matcher != nil && !matcher.Match("", p) {
				continue
			}
			inScope++
			if len(shown) >= maxPickerRows {
				continue
			}
			if filter != "" && !utils.ContainsOrderedAllCharacters(p, filter) {
				continue
			}
			shown = append(shown, p)
		}

		items := recentLines(shown, popupTextWidth())
		pm.SetItems(items)

		// The echo text is cleared when it is drawn, so it is set again on
		// every update; not once the list is closed (this also runs after
		// the key that closed it).
		if mb.IsActive() {
			gecore.Echo.SetText(markScopeStatus(scope.Kind(), inScope, len(all), typingCommand))
			if notice != "" {
				gecore.Echo.AddText("⚠" + notice).WithStyle(theme.ColorEchoRed)
				notice = ""
			}
		}
		return items
	}

	// applyScopeInput runs the input as a scope command when it starts with
	// "|" and reports whether it did, so that Enter does not open a file.
	applyScopeInput := func() bool {
		bytes, _, _ := mb.GetBytes()
		_, name, isCommand := parseMarkInput(string(bytes))
		if !isCommand {
			return false
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return true // "|" alone only shows the candidates in the echo line
		}
		kind, err := pathscope.ParseKind(name)
		if err != nil {
			notice = err.Error() // the input stays as typed
			return true
		}
		scope.Set(kind)
		mb.SetStringAtEnd("") // the text filter starts again from empty
		return true
	}

	bindPmKeymap := func(km *keychord.RootNode) {
		km.Bind("Tab").Do(func() {
			bytes, _, _ := mb.GetBytes()
			if completed, ok := completeMarkScopeInput(string(bytes)); ok {
				mb.SetStringAtEnd(completed)
				return
			}
			if _, _, typingCommand := parseMarkInput(string(bytes)); typingCommand {
				return // no tab character inside a scope command
			}
			mb.Editor().InsertTab()
		})
		km.Bind("Enter").Do(func() {
			if applyScopeInput() {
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
