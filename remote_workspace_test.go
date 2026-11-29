package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoteWorkFile(t *testing.T) {
	cwd := filepath.FromSlash("/c/d")
	for work, want := range map[string]string{
		"hyo":                      "",
		"hyo.txt":                  "",
		"hyo.ge-workspace":         filepath.FromSlash("/c/d/hyo.ge-workspace"),
		"../x/hyo.ge-workspace":    filepath.FromSlash("/c/x/hyo.ge-workspace"),
		"/abs/hyo.ge-workspace":    filepath.FromSlash("/abs/hyo.ge-workspace"),
		"HYO.GE-WORKSPACE":         filepath.FromSlash("/c/d/HYO.GE-WORKSPACE"),
		"sub/dir/hyo.ge-workspace": filepath.FromSlash("/c/d/sub/dir/hyo.ge-workspace"),
		"hyo.ge-workspace.bak":     "",
		"my.project.ge-workspace":  filepath.FromSlash("/c/d/my.project.ge-workspace"),
	} {
		if got := remoteWorkFile(work, cwd); got != want {
			t.Errorf("remoteWorkFile(%q) = %q, want %q", work, got, want)
		}
	}
}

func TestWorkspaceNameOfFile(t *testing.T) {
	for path, want := range map[string]string{
		"/p/hyo.ge-workspace": "hyo",
		"/p/A.GE-WORKSPACE":   "A",
		"hyo.ge-workspace":    "hyo",
		"/p/no-extension":     "no-extension",
		"/p/a.b.ge-workspace": "a.b",
	} {
		if got := workspaceNameOfFile(filepath.FromSlash(path)); got != want {
			t.Errorf("workspaceNameOfFile(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestRemoteNamedFile(t *testing.T) {
	dir := t.TempDir()
	if got := remoteNamedFile("hyo", dir); got != "" {
		t.Errorf("no file yet: got %q, want empty", got)
	}
	file := filepath.Join(dir, "hyo.ge-workspace")
	if err := os.WriteFile(file, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := remoteNamedFile("hyo", dir); got != file {
		t.Errorf("got %q, want %q", got, file)
	}
	if got := remoteNamedFile("other", dir); got != "" {
		t.Errorf("another name: got %q, want empty", got)
	}
}
