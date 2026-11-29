package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
)

func TestQuickOpenParseInput(t *testing.T) {
	cases := []struct {
		in      string
		filter  string
		symbols bool
	}{
		{"", "", false},
		{"main", "main", false},
		{"@", "", true},
		{"@Start", "Start", true},
		{"a@b", "a@b", false}, // only a leading @ switches the list
	}
	for _, c := range cases {
		filter, symbols := quickOpenParseInput(c.in)
		if filter != c.filter || symbols != c.symbols {
			t.Errorf("quickOpenParseInput(%q) = (%q, %v), want (%q, %v)", c.in, filter, symbols, c.filter, c.symbols)
		}
	}
}

func TestQuickOpenMergePaths(t *testing.T) {
	got := quickOpenMergePaths(
		[]string{"/a/x.go", "/a/y.go"},
		[]string{"/a/y.go", "/a/./z.go"},
		[]string{"/a/x.go", "/a/z.go", "/b/w.go"},
	)
	want := []string{"/a/x.go", "/a/y.go", "/a/z.go", "/b/w.go"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestQuickOpenFilterPaths(t *testing.T) {
	paths := []string{"/p/main.go", "/p/mark_format.go", "/p/README.md"}

	if got := quickOpenFilterPaths(paths, "", 10); !reflect.DeepEqual(got, paths) {
		t.Errorf("empty filter: got %v", got)
	}
	if got := quickOpenFilterPaths(paths, "mgo", 10); !reflect.DeepEqual(got, paths[:2]) {
		t.Errorf("mgo: got %v", got)
	}
	if got := quickOpenFilterPaths(paths, "readme", 10); !reflect.DeepEqual(got, paths[2:]) {
		t.Errorf("readme (case-insensitive): got %v", got)
	}
	if got := quickOpenFilterPaths(paths, "", 2); len(got) != 2 {
		t.Errorf("limit: got %v", got)
	}
}

func TestQuickOpenFilterPathsExactName(t *testing.T) {
	paths := []string{"/h/a/main.go.bak", "/h/a/main.go"}
	want := []string{paths[1], paths[0]}
	if got := quickOpenFilterPaths(paths, "main.go", 10); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestQuickOpenFilterPathsExactDirectoryFirst(t *testing.T) {
	// The directory that was typed exactly comes first, even when the name
	// of its file matches less well.
	paths := []string{"/h/gecore/main.go", "/h/ge/domain.go"}
	want := []string{paths[1], paths[0]}
	if got := quickOpenFilterPaths(paths, "ge/main", 10); !reflect.DeepEqual(got, want) {
		t.Errorf("ge/main: got %v, want %v", got, want)
	}

	// ge/main.go is the first of all, wherever it is in the list.
	paths = []string{"/h/gecore/main.go", "/h/gecore/main_test.go", "/h/ge/main.go"}
	if got := quickOpenFilterPaths(paths, "ge/main.go", 10); len(got) == 0 || got[0] != "/h/ge/main.go" {
		t.Errorf("ge/main.go: got %v, want /h/ge/main.go first", got)
	}
}

func TestQuickOpenFilterPathsNoScatteredMatch(t *testing.T) {
	// m, a, i and n are all in excommand_codeaction.go, but in the middle of
	// its words: it is not a match for "main".
	paths := []string{
		"/h/editorleaf/excommand_codeaction.go",
		"/h/ge/main.go",
		"/h/ge/MainWindow.go",
		"/h/ge/my_app_index_nav.go", // the starts of its words
		"/h/ge/domain.go",           // contains "main"
	}
	want := []string{paths[1], paths[2], paths[4], paths[3]}
	if got := quickOpenFilterPaths(paths, "main", 10); !reflect.DeepEqual(got, want) {
		t.Errorf("main: got %v, want %v", got, want)
	}

	// The starts of the words: separators and camelCase.
	for filter, want := range map[string][]string{
		"mw":  {paths[2]},                     // M and W of MainWindow
		"mi":  {paths[3]},                     // my_app_index_nav: m of my, i of index
		"mgo": {paths[1], paths[2], paths[3]}, // m of the name and the word go
		"ecc": nil,                            // not three starts of words of excommand_codeaction.go
		"ec":  {paths[0]},                     // excommand_codeaction
	} {
		got := quickOpenFilterPaths(paths, filter, 10)
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", filter, got, want)
		}
	}
}

func TestQuickOpenOrderFiles(t *testing.T) {
	dirs := []string{"/w"}
	open := []string{"/x/out.go", "/w/b.go", "/wx/f.go"} // /wx is not under /w
	files := []string{"/w/a.go", "/w/b.go", "/w/c.go"}

	// The open file of the workspace first, the other files of the
	// workspace, and then the open files outside of it.
	want := []string{"/w/b.go", "/w/a.go", "/w/c.go", "/x/out.go", "/wx/f.go"}
	if got := quickOpenOrderFiles(open, files, dirs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	// Without a workspace there are only the open files.
	if got := quickOpenOrderFiles(open, nil, nil); !reflect.DeepEqual(got, open) {
		t.Errorf("no workspace: got %v, want %v", got, open)
	}
}

func TestQuickOpenWorkspaceFiles(t *testing.T) {
	root := t.TempDir()
	write := func(rel string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go")
	write("sub/b.go")
	write(".git/config")
	write("node_modules/m/index.js")
	write(".gitignore") // a hidden file is a file: it is listed

	got := quickOpenWorkspaceFiles([]string{root}, 100)
	want := []string{
		filepath.Join(root, ".gitignore"),
		filepath.Join(root, "a.go"),
		filepath.Join(root, "sub", "b.go"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}

	if got := quickOpenWorkspaceFiles([]string{root}, 2); len(got) != 2 {
		t.Errorf("limit: got %v", got)
	}
	if got := quickOpenWorkspaceFiles([]string{filepath.Join(root, "none"), ""}, 10); len(got) != 0 {
		t.Errorf("missing directory: got %v", got)
	}
}

func TestQuickOpenFilterSymbols(t *testing.T) {
	sym := func(path, name string) quickOpenSymbol {
		return quickOpenSymbol{path: path, symbol: editorleaf.Symbol{Name: name}}
	}
	sources := [][]quickOpenSymbol{
		{sym("/p/a.go", "StartServer"), sym("/p/a.go", "Stop")},
		{sym("/p/b.go", "startClient")},
	}

	got := quickOpenFilterSymbols(sources, "", 10)
	if len(got) != 3 || got[0].symbol.Name != "StartServer" || got[2].symbol.Name != "startClient" {
		t.Errorf("empty filter: got %v", got)
	}
	got = quickOpenFilterSymbols(sources, "start", 10)
	if len(got) != 2 || got[0].path != "/p/a.go" || got[1].path != "/p/b.go" {
		t.Errorf("start (the current file first): got %v", got)
	}
	if got := quickOpenFilterSymbols(sources, "", 1); len(got) != 1 {
		t.Errorf("limit: got %v", got)
	}
}

func TestQuickOpenSymbolLine(t *testing.T) {
	s := quickOpenSymbol{
		path: "/home/u/ge/main.go",
		symbol: editorleaf.Symbol{
			Name:     "main",
			Kind:     "func",
			Location: editorleaf.Location{Pos: editbuffer.RowsPos{RowIndex: 11}},
		},
	}
	if got, want := quickOpenSymbolLine(s, "/home/u"), "main  func  ge/main.go:12"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	s.symbol.Kind = ""
	if got, want := quickOpenSymbolLine(s, "/home/u"), "main  ge/main.go:12"; got != want {
		t.Errorf("no kind: got %q, want %q", got, want)
	}
}
