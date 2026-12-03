package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirWorkspaceFile(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "hyo")
	if err := os.Mkdir(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := dirWorkspaceFile(proj); got != "" {
		t.Errorf("no file: got %q", got)
	}
	file := filepath.Join(proj, "hyo.ge-workspace")
	if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := dirWorkspaceFile(proj); got != file {
		t.Errorf("got %q, want %q", got, file)
	}
	// "." resolves to the directory name.
	t.Chdir(proj)
	if got := dirWorkspaceFile("."); got != file {
		t.Errorf("\".\": got %q, want %q", got, file)
	}
	// A directory with that name is not a workspace file.
	other := filepath.Join(root, "x")
	if err := os.MkdirAll(filepath.Join(other, "x.ge-workspace"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := dirWorkspaceFile(other); got != "" {
		t.Errorf("directory: got %q", got)
	}
}
