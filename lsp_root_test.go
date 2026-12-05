package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ge-editor/gecore/workspace"
)

// touch creates path (and its directories) as an empty file; a path ending in
// "/" is a directory.
func touch(t *testing.T, path string) {
	t.Helper()
	if path[len(path)-1] == '/' {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLspRootFor(t *testing.T) {
	base := t.TempDir()
	// A home directory that is not above anything under test.
	t.Setenv("HOME", filepath.Join(base, "home"))
	p := func(parts ...string) string { return filepath.Join(append([]string{base}, parts...)...) }

	ws := func(dirs ...string) *workspace.Workspace { return &workspace.Workspace{Directories: dirs} }

	// A project with go.mod, and a workspace that has no directory ("ge file.go").
	touch(t, p("proj", "go.mod"))
	touch(t, p("proj", "pkg", "x.go"))
	if got := lspRootFor(ws(), p("proj", "pkg", "x.go")); got != p("proj") {
		t.Errorf("no workspace directory, go.mod above: got %q, want %q", got, p("proj"))
	}

	// Nested modules in one repository: the nearest go.mod wins.
	touch(t, p("repo", ".git")+"/")
	touch(t, p("repo", "go.mod"))
	touch(t, p("repo", "sub", "go.mod"))
	touch(t, p("repo", "sub", "x.go"))
	touch(t, p("repo", "y.go"))
	if got := lspRootFor(ws(), p("repo", "sub", "x.go")); got != p("repo", "sub") {
		t.Errorf("nested module: got %q, want %q", got, p("repo", "sub"))
	}
	if got := lspRootFor(ws(), p("repo", "y.go")); got != p("repo") {
		t.Errorf("outer module: got %q, want %q", got, p("repo"))
	}

	// Nothing marks a project: the directory of the file.
	touch(t, p("loose", "x.go"))
	if got := lspRootFor(ws(), p("loose", "x.go")); got != p("loose") {
		t.Errorf("no marker: got %q, want %q", got, p("loose"))
	}

	// A marker above the workspace's directory is not taken.
	touch(t, p("top", "go.mod"))
	touch(t, p("top", "inner", "x.go"))
	if got := lspRootFor(ws(p("top", "inner")), p("top", "inner", "x.go")); got != p("top", "inner") {
		t.Errorf("marker above the workspace directory: got %q, want %q", got, p("top", "inner"))
	}

	// A marker inside the workspace's directory is.
	touch(t, p("w", "go.mod"))
	touch(t, p("w", "a", "b", "x.go"))
	if got := lspRootFor(ws(p("w")), p("w", "a", "b", "x.go")); got != p("w") {
		t.Errorf("marker inside the workspace directory: got %q, want %q", got, p("w"))
	}

	// Several directories: the deepest one that contains the file bounds the
	// search, so the go.mod of w, above w/a, is not taken.
	touch(t, p("w", "a", "x.go"))
	if got := lspRootFor(ws(p("w", "unrelated"), p("w", "a"), p("w")), p("w", "a", "x.go")); got != p("w", "a") {
		t.Errorf("deepest workspace directory: got %q, want %q", got, p("w", "a"))
	}

	// The home directory is never a project root, even with a .git in it.
	touch(t, p("home", ".git")+"/")
	touch(t, p("home", "proj", "x.go"))
	if got := lspRootFor(ws(), p("home", "proj", "x.go")); got != p("home", "proj") {
		t.Errorf("under the home directory: got %q, want %q", got, p("home", "proj"))
	}
}

func TestLspRootForGoWork(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", filepath.Join(base, "home"))
	p := func(parts ...string) string { return filepath.Join(append([]string{base}, parts...)...) }
	ws := func(dirs ...string) *workspace.Workspace { return &workspace.Workspace{Directories: dirs} }

	// Modules joined by a go.work above them: one root for all of them.
	touch(t, p("dev", "go.work"))
	touch(t, p("dev", "ge", "go.mod"))
	touch(t, p("dev", "ge", "main.go"))
	touch(t, p("dev", "lib", "go.mod"))
	touch(t, p("dev", "lib", "pkg", "x.go"))
	for _, f := range []string{p("dev", "ge", "main.go"), p("dev", "lib", "pkg", "x.go")} {
		if got := lspRootFor(ws(), f); got != p("dev") {
			t.Errorf("module under go.work: %s: got %q, want %q", f, got, p("dev"))
		}
		if got := lspRootFor(ws(p("dev")), f); got != p("dev") {
			t.Errorf("module under go.work, workspace dev: %s: got %q, want %q", f, got, p("dev"))
		}
	}

	// A go.work above the workspace's directory is not taken, as any marker.
	if got := lspRootFor(ws(p("dev", "ge")), p("dev", "ge", "main.go")); got != p("dev", "ge") {
		t.Errorf("go.work above the workspace directory: got %q, want %q", got, p("dev", "ge"))
	}

	// Without a go.work the nearest go.mod stays the root.
	touch(t, p("solo", ".git")+"/")
	touch(t, p("solo", "m", "go.mod"))
	touch(t, p("solo", "m", "x.go"))
	if got := lspRootFor(ws(), p("solo", "m", "x.go")); got != p("solo", "m") {
		t.Errorf("no go.work: got %q, want %q", got, p("solo", "m"))
	}
}
