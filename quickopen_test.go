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
