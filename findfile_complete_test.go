package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasSiblingWithPrefix(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, isDir bool) {
		p := filepath.Join(dir, name)
		var err error
		if isDir {
			err = os.Mkdir(p, 0o755)
		} else {
			err = os.WriteFile(p, nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	mk(".git", true)
	mk(".gitignore", false)
	mk("src", true)
	mk("scratch.txt", false) // has the letters of "src", but does not begin with them
	mk("ge", true)
	mk("gecore.go", false)
	mk("docs", true)
	mk("docs2", true)
	mk("only", true)

	sep := string(filepath.Separator)
	for typed, want := range map[string]bool{
		".git":       true, // .git/ and .gitignore
		"ge":         true, // ge/ and gecore.go
		"docs":       true, // docs/ and docs2/
		"src":        false,
		"only":       false,
		".git" + sep: false, // complete already
		"gone":       false,
		".":          false,
		"..":         false,
		"":           false,
	} {
		path := dir + sep + typed
		if got := hasSiblingWithPrefix(path); got != want {
			t.Errorf("hasSiblingWithPrefix(%q) = %v, want %v", path, got, want)
		}
	}

	// A relative path is looked up in the current directory.
	t.Chdir(dir)
	if !hasSiblingWithPrefix(".git") || hasSiblingWithPrefix("src") {
		t.Error("relative paths")
	}
}
