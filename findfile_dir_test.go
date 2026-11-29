package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFindFileStartDir(t *testing.T) {
	root := t.TempDir()
	mkdir := func(name string) string {
		t.Helper()
		d := filepath.Join(root, name)
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
		return d
	}
	touch := func(dir, name string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	last, ws1, ws2, empty, edit := mkdir("last"), mkdir("ws1"), mkdir("ws2"), mkdir("empty"), mkdir("edit")
	touch(ws1, "f.txt")
	// The file being edited, on the disk; a buffer whose file is not on the
	// disk; a directory that was removed (never created); a file.
	editing := touch(edit, "main.go")
	notSaved := filepath.Join(edit, "new.go")
	gone := filepath.Join(root, "gone")
	file := touch(root, "file")
	const cwd = "/the/cwd"

	cases := []struct {
		name    string
		last    string
		current string
		dirs    []string
		want    string
	}{
		// 1. the last directory
		{"the last directory comes first", last, editing, []string{ws1, ws2}, last},
		// 2a. no last directory: the directory of the file being edited
		{"no last directory: the file being edited", "", editing, []string{ws1, ws2}, edit},
		{"the last directory was removed", gone, editing, []string{ws1}, edit},
		{"the last directory is a file", file, editing, []string{ws1}, edit},
		// 2b. the file is not on the disk: the workspace
		{"a file that is not on the disk: the workspace", "", notSaved, []string{ws1, ws2}, ws1},
		{"a buffer without a file: the workspace", "", "", []string{ws1, ws2}, ws1},
		{"the file was removed with its directory", "", filepath.Join(gone, "x.go"), []string{ws2}, ws2},
		{"the current path is a directory", "", edit, []string{ws1}, ws1},
		{"the first directory of the workspace was removed", "", "", []string{gone, ws2}, ws2},
		{"a file in the workspace is skipped", "", "", []string{file, ws2}, ws2},
		{"an empty directory can be used", empty, "", []string{ws1}, empty},
		// 3. cwd
		{"nothing can be used: cwd", gone, notSaved, []string{gone, file}, cwd},
		{"nothing at all: cwd", "", "", nil, cwd},
	}
	for _, c := range cases {
		if got := findFileStartDir(c.last, c.current, c.dirs, cwd); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFindFileStartDirUnreadableAndLink(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "ws")
	if err := os.Mkdir(ws, 0o755); err != nil {
		t.Fatal(err)
	}

	// A symbolic link to a directory is a directory.
	link := filepath.Join(root, "link")
	if err := os.Symlink(ws, link); err == nil {
		if got := findFileStartDir(link, "", nil, "/cwd"); got != link {
			t.Errorf("link: got %q, want %q", got, link)
		}
	}

	// A directory that cannot be read is skipped.
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return // permissions are not checked there
	}
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	if got := findFileStartDir(locked, "", []string{ws}, "/cwd"); got != ws {
		t.Errorf("unreadable: got %q, want %q", got, ws)
	}
}
