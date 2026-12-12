package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/popupmenu"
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
//	text      files: the files under the directories of the current
//	          workspace (the open ones first), then the open files that are
//	          not under them; the recently opened files are not listed here
//	          (recent-open lists them). "dir/name" narrows to the file name
//	          in a directory dir
//	@text     definitions: the symbols of the current file and of the open
//	          files of the same file type (the same language mode); Enter
//	          moves to the definition, leaving a mark where the cursor was
//
// The symbols come from the language servers (the same as ESC x
// lsp-document-symbols), which answer later: the list fills when they do.
// A file without a language server has no symbols.

const (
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

// quickOpenRanks is the number of ranks quickOpenMatchRank gives.
const quickOpenRanks = 8

// quickOpenIsWordSep tells whether r separates the words of a file name.
func quickOpenIsWordSep(r rune) bool {
	return r == '_' || r == '-' || r == '.' || r == ' '
}

// quickOpenWordMatch tells whether all the characters of filter (in lower
// case) are in name in order, each one either at the start of a word of name
// or right after the one before it. A word starts at the beginning of name,
// after a separator (_ - . and space) and at a capital letter after a lower
// case letter (camelCase).
//
//	"mf"  matches mark_format.go   (m of mark, f of format)
//	"mgo" matches main.go          (m of main, g of go, o after g)
//	"mw"  matches MainWindow.go    (M, W)
//	"main" does not match excommand_codeaction.go: its m, a, i and n are in
//	the middle of words, scattered
//
// A match of scattered characters is what makes unrelated files appear.
func quickOpenWordMatch(name, filter string) bool {
	fr := []rune(filter)
	if len(fr) == 0 {
		return true
	}
	nr := []rune(name)
	low := make([]rune, len(nr))
	start := make([]bool, len(nr))
	for i, r := range nr {
		low[i] = unicode.ToLower(r)
		switch {
		case i == 0:
			start[i] = true
		case quickOpenIsWordSep(nr[i-1]):
			start[i] = !quickOpenIsWordSep(r)
		case unicode.IsLower(nr[i-1]) && unicode.IsUpper(r):
			start[i] = true
		}
	}

	// match tells whether fr[fi:] can be placed from position j of name on,
	// where j is just after the character that fr[fi-1] was placed on.
	memo := map[[2]int]bool{}
	var match func(fi, j int) bool
	match = func(fi, j int) bool {
		if fi == len(fr) {
			return true
		}
		key := [2]int{fi, j}
		if v, ok := memo[key]; ok {
			return v
		}
		res := false
		for p := j; p < len(low) && !res; p++ {
			if low[p] != fr[fi] {
				continue
			}
			if start[p] || (fi > 0 && p == j) {
				res = match(fi+1, p+1)
			}
		}
		memo[key] = res
		return res
	}
	return match(0, 0)
}

// quickOpenMatchRank tells how well path matches filter, case-insensitively;
// a smaller rank is a better match, and -1 is no match.
//
// The name of the file is what is typed for, so the text after the last "/"
// of filter is matched with the name of the file, and not with the whole path
// (the characters of the directories would match almost any filter):
//
//	0  the name is it
//	1  the name starts with it (or it is empty: "ge/")
//	2  the name contains it
//	3  the name has all its characters at the starts of its words, in order
//	   (quickOpenWordMatch): "mf" for mark_format.go
//
// Characters that are only scattered in the name do not match.
//
// What is before the last "/" names the directories just above the file:
// "ge/main.go" is main.go in a directory ge, "a/b/x" is x in the directory b
// of a directory a. Each segment must be contained in the directory name at
// its place. A directory whose name is the segment itself comes before one
// that only contains it, whatever the name of the file is: with "ge/main",
// ge/main.go comes before gecore/main.go and before gecore/main_test.go
// (the directory is what was said exactly).
//
// The rank is dirRank*4 + nameRank (dirRank is 0 for no segments, 1 when a
// directory only contains its segment).
func quickOpenMatchRank(path, filter string) int {
	if filter == "" {
		return 0
	}
	f := strings.ToLower(filepath.ToSlash(filter))
	namePart := f
	var segs []string
	if i := strings.LastIndex(f, "/"); i >= 0 {
		namePart = f[i+1:]
		for _, seg := range strings.Split(f[:i], "/") {
			if seg != "" {
				segs = append(segs, seg)
			}
		}
	}

	// The name keeps its case for the words of camelCase.
	orig := filepath.ToSlash(path)
	origName, parent := orig, ""
	if slash := strings.LastIndex(orig, "/"); slash >= 0 {
		origName, parent = orig[slash+1:], strings.ToLower(orig[:slash])
	}
	name := strings.ToLower(origName)

	nameRank := 0
	switch {
	case name == namePart && namePart != "":
	case namePart == "" || strings.HasPrefix(name, namePart):
		nameRank = 1
	case strings.Contains(name, namePart):
		nameRank = 2
	case quickOpenWordMatch(origName, namePart):
		nameRank = 3
	default:
		return -1
	}

	dirRank := 0
	if len(segs) > 0 {
		comps := strings.Split(parent, "/")
		if len(comps) < len(segs) {
			return -1
		}
		comps = comps[len(comps)-len(segs):]
		for i, seg := range segs {
			switch {
			case comps[i] == seg:
			case strings.Contains(comps[i], seg):
				dirRank = 1
			default:
				return -1
			}
		}
	}
	return dirRank*4 + nameRank
}

// quickOpenFilterPaths keeps the paths that match filter (see
// quickOpenMatchRank), the better matches first and, among the same rank, in
// the order given; at most limit of them. The limit is applied after the
// ordering, so a good match is not cut off by poor ones that came earlier.
func quickOpenFilterPaths(paths []string, filter string, limit int) []string {
	var ranked [quickOpenRanks][]string
	for _, p := range paths {
		if r := quickOpenMatchRank(p, filter); r >= 0 {
			ranked[r] = append(ranked[r], p)
		}
	}
	out := make([]string, 0, min(len(paths), limit))
	for _, list := range ranked {
		for _, p := range list {
			if len(out) >= limit {
				return out
			}
			out = append(out, p)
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

// quickOpenUnderDirs tells whether path is one of dirs or under one of them.
func quickOpenUnderDirs(path string, dirs []string) bool {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
		if err != nil {
			continue
		}
		if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// quickOpenOrderFiles puts the candidates in order: the files of the
// workspace come first, the open ones among them before the others, and the
// open files that are not under the directories of the workspace last. A file
// is only once in the list. The order is what is kept among the files that
// match the input equally well (see quickOpenFilterPaths).
func quickOpenOrderFiles(open, workspaceFiles, dirs []string) []string {
	var openIn, openOut []string
	for _, p := range open {
		if quickOpenUnderDirs(p, dirs) {
			openIn = append(openIn, p)
		} else {
			openOut = append(openOut, p)
		}
	}
	return quickOpenMergePaths(openIn, workspaceFiles, openOut)
}

// quickOpenFiles are all the candidates of the file list: the files of the
// workspace and the open files, but not the recently opened files.
func quickOpenFiles() []string {
	var dirs []string
	if w := workspace.Current(); w != nil {
		dirs = w.Directories
	}
	return quickOpenOrderFiles(
		quickOpenOpenFiles(),
		quickOpenWorkspaceFiles(dirs, quickOpenWalkMax),
		dirs,
	)
}

// quickOpenStateMarks are the states of the files as the mode line shows them
// (editbuffer.StateMark) for the open ones, and blanks for the others.
func quickOpenStateMarks(paths []string) []string {
	marks := make([]string, len(paths))
	for i, p := range paths {
		marks[i] = editbuffer.StateMarkNone
		if editorleaf.BufferSets == nil {
			continue
		}
		if eb := editorleaf.BufferSets.Find(p); eb != nil {
			marks[i] = eb.StateMark()
		}
	}
	return marks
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

// quickOpenFilterSymbols keeps the symbols whose name matches filter
// (utils.MatchRank: "Open" and "opF" find OpenFile, the characters that are
// only scattered in a name do not), the better matches first; at most limit
// of them. Among the same rank the order is kept: the current file first,
// each file in the order of the document.
func quickOpenFilterSymbols(sources [][]quickOpenSymbol, filter string, limit int) []quickOpenSymbol {
	var all []quickOpenSymbol
	for _, src := range sources {
		all = append(all, src...)
	}
	idx := utils.RankIndexes(len(all), limit, func(i int) int {
		return utils.MatchRank(all[i].symbol.Name, filter)
	})
	out := make([]quickOpenSymbol, len(idx))
	for k, i := range idx {
		out[k] = all[i]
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
			items = withStateMarks(quickOpenStateMarks(shownFiles),
				recentLines(shownFiles, popupTextWidth()-stateMarkWidth))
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
