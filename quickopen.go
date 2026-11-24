package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// Alt+p: quick open, after Ctrl+P of VS Code.
//
// A minibuffer with a popup list. What is typed narrows the list; Enter
// opens the chosen file in the current pane.
//
//	text      files: the open files, then the most recently opened files
//	          (quickOpenRecentMax of them), then the files under the
//	          directories of the current workspace
//	@text     definitions: the symbols of the current file and of the open
//	          files of the same file type (the same language mode); Enter
//	          moves to the definition, leaving a mark where the cursor was
//
// The symbols come from the language servers (the same as ESC x
// lsp-document-symbols), which answer later: the list fills when they do.
// A file without a language server has no symbols.

const (
	// quickOpenRecentMax is how many of the recently opened files are
	// candidates.
	quickOpenRecentMax = 32

	// quickOpenWalkMax bounds the files taken from the directories of the
	// workspace, so that a huge tree cannot make the list slow to open.
	quickOpenWalkMax = 20000

	// quickOpenSymbolPrefix, as the first character of the input, switches
	// to the definitions.
	quickOpenSymbolPrefix = "@"
)

// quickOpenParseInput splits the input into the text to narrow the list with
// and whether the list is of definitions ("@name").
func quickOpenParseInput(input string) (filter string, symbols bool) {
	if strings.HasPrefix(input, quickOpenSymbolPrefix) {
		return input[len(quickOpenSymbolPrefix):], true
	}
	return input, false
}

// quickOpenMergePaths joins the lists of paths in order, without a path that
// was already given by an earlier list.
func quickOpenMergePaths(lists ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, p := range list {
			p = filepath.Clean(p)
			if seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// quickOpenFilterPaths keeps the paths that contain all the characters of
// filter in order (case-insensitively, as the other pickers do), at most
// limit of them.
func quickOpenFilterPaths(paths []string, filter string, limit int) []string {
	out := make([]string, 0, min(len(paths), limit))
	for _, p := range paths {
		if filter != "" && !utils.ContainsOrderedAllCharacters(p, filter) {
			continue
		}
		out = append(out, p)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// quickOpenOpenFiles are the files of the open buffers, the most recently
// used first. Buffers that are not files (scratch buffers) are left out.
func quickOpenOpenFiles() []string {
	if editorleaf.BufferSets == nil {
		return nil
	}
	var out []string
	for _, bs := range *editorleaf.BufferSets {
		p := bs.GetPath()
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// quickOpenRecentFiles are the most recently opened files that still exist,
// at most limit of them.
func quickOpenRecentFiles(limit int) []string {
	var out []string
	for _, f := range state.RecentFiles() {
		if len(out) >= limit {
			break
		}
		if info, err := os.Stat(f.Path); err != nil || info.IsDir() {
			continue
		}
		out = append(out, f.Path)
	}
	return out
}

// quickOpenWalkSkipDir tells whether the directory is not looked into:
// hidden directories (.git ...) and node_modules.
func quickOpenWalkSkipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

// quickOpenWorkspaceFiles are the regular files under dirs, at most limit of
// them, in the order of the directories and then by name.
func quickOpenWorkspaceFiles(dirs []string, limit int) []string {
	var out []string
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		root := dir
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir // a directory that cannot be read
				}
				return nil
			}
			if d.IsDir() {
				if path != root && quickOpenWalkSkipDir(d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if len(out) >= limit {
				return filepath.SkipAll
			}
			out = append(out, path)
			return nil
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}

// quickOpenFiles are all the candidates of the file list.
func quickOpenFiles() []string {
	var dirs []string
	if w := workspace.Current(); w != nil {
		dirs = w.Directories
	}
	return quickOpenMergePaths(
		quickOpenOpenFiles(),
		quickOpenRecentFiles(quickOpenRecentMax),
		quickOpenWorkspaceFiles(dirs, quickOpenWalkMax),
	)
}

// ---- definitions ----

// quickOpenSymbol is a definition and the file it is in.
type quickOpenSymbol struct {
	path   string
	symbol editorleaf.Symbol
}

// quickOpenLangName is the name of the language mode (the file type) of eb.
func quickOpenLangName(eb *editbuffer.EditBuffer) string {
	if m := eb.GetLangMode(); m != nil && *m != nil {
		return (*m).Name()
	}
	return ""
}

// quickOpenSymbolTargets are the buffers whose definitions are listed: cur,
// and then the other open buffers of the same file type.
func quickOpenSymbolTargets(cur *editbuffer.EditBuffer) []*editbuffer.EditBuffer {
	if cur == nil {
		return nil
	}
	targets := []*editbuffer.EditBuffer{cur}
	if editorleaf.BufferSets == nil {
		return targets
	}
	kind := quickOpenLangName(cur)
	for _, bs := range *editorleaf.BufferSets {
		eb := bs.EditBuffer
		if eb == nil || eb == cur || eb.GetPath() == "" {
			continue
		}
		if quickOpenLangName(eb) == kind {
			targets = append(targets, eb)
		}
	}
	return targets
}

// quickOpenFilterSymbols keeps the symbols whose name contains all the
// characters of filter in order, at most limit of them. The order is kept:
// the current file first, each file in the order of the document.
func quickOpenFilterSymbols(sources [][]quickOpenSymbol, filter string, limit int) []quickOpenSymbol {
	var out []quickOpenSymbol
	for _, src := range sources {
		for _, s := range src {
			if filter != "" && !utils.ContainsOrderedAllCharacters(s.symbol.Name, filter) {
				continue
			}
			out = append(out, s)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// quickOpenSymbolLine is one row of the definition list: the name, its kind,
// and where it is ("folder/file.go:12").
func quickOpenSymbolLine(s quickOpenSymbol, home string) string {
	line := s.symbol.Name
	if s.symbol.Kind != "" {
		line += "  " + s.symbol.Kind
	}
	return fmt.Sprintf("%s  %s:%d", line, fileLabel(s.path, home), s.symbol.Location.Pos.RowIndex+1)
}

// ---- the picker ----

func startQuickOpen(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}

	files := quickOpenFiles()
	home := userHome()
	var cur *editbuffer.EditBuffer
	if editorleaf.BufferSets != nil {
		cur = editorleaf.BufferSets.Find(editor.GetPath())
	}

	pm := manager.NewPopupmenuManager()
	closed := false
	closeAll := func() {
		closed = true
		pm.Close()
		mb.Close()
	}

	// shownFiles and shownSymbols are what the rows of the popup are of;
	// only the one of the current kind of list is used.
	var shownFiles []string
	var shownSymbols []quickOpenSymbol

	// The definitions are asked for when the list of them is first wanted.
	// sources[i] are the symbols of the i-th target, so that the order does
	// not depend on which server answers first.
	var (
		sources   [][]quickOpenSymbol
		requested bool
		pending   int
		lastErr   error
	)

	var updateItems func() []string

	requestSymbols := func() {
		requested = true
		targets := quickOpenSymbolTargets(cur)
		sources = make([][]quickOpenSymbol, len(targets))
		pending = len(targets)
		for i, eb := range targets {
			path := eb.GetPath()
			lspService{}.DocumentSymbols(eb, func(symbols []editorleaf.Symbol, err error) {
				if closed || !pm.IsActive() || !mb.IsActive() {
					return // the list was closed before the server answered
				}
				pending--
				if err != nil {
					lastErr = err
				} else {
					list := make([]quickOpenSymbol, len(symbols))
					for j, s := range symbols {
						list[j] = quickOpenSymbol{path: path, symbol: s}
					}
					sources[i] = list
				}
				updateItems()
			})
		}
	}

	updateItems = func() []string {
		bytes, _, _ := mb.GetBytes()
		filter, symbols := quickOpenParseInput(string(bytes))

		var items []string
		status := ""
		if symbols {
			if !requested {
				requestSymbols()
			}
			shownSymbols = quickOpenFilterSymbols(sources, filter, maxPickerRows)
			items = make([]string, len(shownSymbols))
			for i, s := range shownSymbols {
				items[i] = quickOpenSymbolLine(s, home)
			}
			switch {
			case pending > 0:
				status = fmt.Sprintf("Loading definitions... (%d)", pending)
			case len(shownSymbols) == 0 && lastErr != nil:
				status = "No definitions: " + lastErr.Error()
			default:
				status = fmt.Sprintf("definitions: %d", len(shownSymbols))
			}
		} else {
			shownFiles = quickOpenFilterPaths(files, filter, maxPickerRows)
			items = recentLines(shownFiles, popupTextWidth())
			status = fmt.Sprintf("%d files   @name: definitions of this file type", len(files))
		}
		pm.SetItems(items)

		// The echo text is cleared when it is drawn, so it is set again on
		// every update; not once the list is closed (this also runs after
		// the key that closed it).
		if mb.IsActive() {
			gecore.Echo.SetText(status)
		}
		return items
	}

	bindPmKeymap := func(km *keychord.RootNode) {
		km.Bind("Enter").Do(func() {
			index, _ := pm.GetItem()
			bytes, _, _ := mb.GetBytes()
			_, symbols := quickOpenParseInput(string(bytes))

			if symbols {
				if index < 0 || index >= len(shownSymbols) {
					return
				}
				s := shownSymbols[index]
				closeAll()
				if err := editor.GotoLocation(s.path, s.symbol.Location.Pos); err != nil {
					gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
				}
				return
			}

			if index < 0 || index >= len(shownFiles) {
				return
			}
			path := shownFiles[index]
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

	mbSession := editorleaf.NewSession("Open: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		pm.SetItems(updateItems()) // here, need first layout drawing.

		KeysetMinibufferCommon(km, miniEditor)
		bindPmKeymap(km)
	})
	mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
		updateItems()
	})
	// The minibuffer is active only now: show the status in the echo line.
	updateItems()
}
