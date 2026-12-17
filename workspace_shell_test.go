//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ge-editor/gecore/workspace"
)

// The workspaces of these tests are not registered (workspace.New): only
// their name, directories and file matter here.
func TestWorkspaceShellDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	initialDir, err := workspace.InitialDir()
	if err != nil {
		t.Fatal(err)
	}
	defaultFile, err := workspace.DefaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(defaultFile), 0o755); err != nil {
		t.Fatal(err)
	}

	proj := filepath.Join(tmp, "a.a")
	other := filepath.Join(tmp, "other")
	for _, d := range []string{proj, other} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(proj)
	initialFile := filepath.Join(initialDir, "id"+workspace.FileExt)

	tests := []struct {
		name string
		w    *workspace.Workspace
		want string
	}{
		{"ge . (not saved)", &workspace.Workspace{Name: "a_a", Directories: []string{proj}, FilePath: initialFile}, proj},
		// A saved workspace is named after its file (workspace.NameOfFile).
		{"saved", &workspace.Workspace{Name: "w", Directories: []string{proj}, FilePath: filepath.Join(other, "w"+workspace.FileExt)}, other},
		{"default", &workspace.Workspace{Name: workspace.DefaultName, FilePath: defaultFile}, filepath.Dir(defaultFile)},
		{"renamed default", &workspace.Workspace{Name: "rename", FilePath: defaultFile}, proj},
		{"from the menu (not saved)", &workspace.Workspace{Name: "m", FilePath: initialFile}, proj},
		{"directory missing", &workspace.Workspace{Name: "g", Directories: []string{filepath.Join(tmp, "gone")}, FilePath: initialFile}, initialDir},
		{"no workspace", nil, initialDir},
	}
	for _, tt := range tests {
		got, err := workspaceShellDir(tt.w)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSuggestedWorkspaceFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	initialDir, err := workspace.InitialDir()
	if err != nil {
		t.Fatal(err)
	}
	defaultFile, err := workspace.DefaultFilePath()
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(tmp, "a.a")
	x := filepath.Join(tmp, "x")
	for _, d := range []string{proj, x} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	initialFile := filepath.Join(initialDir, "id"+workspace.FileExt)

	t.Chdir(proj)
	for _, tt := range []struct {
		name string
		w    *workspace.Workspace
		want string
	}{
		{"ge .", &workspace.Workspace{Name: "a_a", Directories: []string{proj}, FilePath: initialFile}, "./a_a.ge-workspace"},
		{"renamed", &workspace.Workspace{Name: "rename", Directories: []string{proj}, FilePath: initialFile}, "./rename.ge-workspace"},
		{"from the menu", &workspace.Workspace{Name: "m", FilePath: initialFile}, "./m.ge-workspace"},
		{"renamed default", &workspace.Workspace{Name: "rename", Directories: []string{x}, FilePath: defaultFile}, "./rename.ge-workspace"},
	} {
		if got := suggestedWorkspaceFile(tt.w); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	// ~/x: ge ../a.a
	t.Chdir(x)
	w := &workspace.Workspace{Name: "a_a", Directories: []string{proj}, FilePath: initialFile}
	if got, want := suggestedWorkspaceFile(w), filepath.Join(proj, "a_a.ge-workspace"); got != want {
		t.Errorf("ge ../a.a: got %q, want %q", got, want)
	}
	// The file "ge DIR" looks for is the one suggested.
	if got, want := dirWorkspacePath(proj), filepath.Join(proj, "a_a.ge-workspace"); got != want {
		t.Errorf("dirWorkspacePath: got %q, want %q", got, want)
	}
}
