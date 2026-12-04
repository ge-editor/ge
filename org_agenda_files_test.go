package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
)

// An open Org file is an agenda file wherever it is, also when no Org file is
// in the scope.
func TestAgendaFilesHaveTheOpenOrgFiles(t *testing.T) {
	old := editorleaf.BufferSets
	defer func() { editorleaf.BufferSets = old }()
	editorleaf.BufferSets = &buffer.BufferSets{}

	dir := t.TempDir()
	path := filepath.Join(dir, "notes.org")
	if err := os.WriteFile(path, []byte("* TODO a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "notes.txt")
	os.WriteFile(other, []byte("x\n"), 0o644)
	for _, p := range []string{path, other} {
		if err := editorleaf.BufferSets.Ensure(p); err != nil {
			t.Fatal(err)
		}
	}

	files := agendaFiles()
	if !slices.Contains(files, path) {
		t.Fatalf("the open Org file is not an agenda file: %v", files)
	}
	if slices.Contains(files, other) {
		t.Fatalf("a file that is not Org is an agenda file: %v", files)
	}
	if n := len(slices.Compact(slices.Clone(files))); n != len(files) {
		t.Fatalf("twice: %v", files)
	}
}
