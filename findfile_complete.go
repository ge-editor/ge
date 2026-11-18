package main

import (
	"os"
	"path/filepath"
	"strings"
)

// hasSiblingWithPrefix reports whether the typed path of Find file (C-x C-f)
// is also the beginning of the name of another entry of its directory.
//
// Typing ".git" in a directory that has ".git/" and ".gitignore" must not add
// the "/" that turns ".git" into the directory: the user may want ".gitignore"
// (or ".github/"), and the "/" and the listing of the directory would take
// them away. The "/" is added only when the directory is the one thing that
// the typed name can be.
//
// A path that ends with a separator is complete, and so are "." and "..".
func hasSiblingWithPrefix(path string) bool {
	dir, base := filepath.Split(path)
	if base == "" || base == "." || base == ".." {
		return false
	}
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if name := e.Name(); name != base && strings.HasPrefix(name, base) {
			return true
		}
	}
	return false
}
