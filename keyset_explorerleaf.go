package main

import (
	"github.com/ge-editor/explorerleaf"
	"github.com/ge-editor/keychord"
)

// KeysetExplorerleaf binds the keys of the explorer. Window and global keys
// (C-x o, ESC x ...) come from the layers before the leaf. A key bound
// nowhere here is typed into the filter.
func KeysetExplorerleaf(km *keychord.RootNode, ex *explorerleaf.ExplorerLeaf) {
	km.Bind("Up").Do(ex.MoveUp)
	km.Bind("Ctrl+P").Do(ex.MoveUp)
	km.Bind("Down").Do(ex.MoveDown)
	km.Bind("Ctrl+N").Do(ex.MoveDown)

	km.Bind("PgUp").Do(ex.PageUp)
	km.Bind("Alt+v").Do(ex.PageUp)
	km.Bind("PgDn").Do(ex.PageDown)
	km.Bind("Ctrl+V").Do(ex.PageDown)

	km.Bind("Home").Do(ex.Home)
	km.Bind("Esc", "<").Do(ex.Home)
	km.Bind("End").Do(ex.End)
	km.Bind("Esc", ">").Do(ex.End)

	km.Bind("Enter").Do(ex.Activate)

	// Filter
	km.Bind("Backspace").Do(ex.BackspaceFilter)
	km.Bind("Ctrl+H").Do(ex.BackspaceFilter)
	km.Bind("Ctrl+U").Do(ex.ClearFilter)

	km.Bind("Ctrl+L").Do(ex.Reload)
	km.Bind("Tab").Do(ex.NextMode)

	// Search: C-s opens the search form (explorer_search_form.go). When Tab
	// brings the pane to the Search mode the form is opened too. + and -
	// fold the result tree (handled by the leaf).
	km.Bind("Ctrl+S").Do(func() { startExplorerSearch(ex) })
	ex.SetModeEntered(func(name string) {
		if name == "Search" {
			startExplorerSearchForm(ex)
		}
	})
}
