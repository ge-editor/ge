package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
)

func TestLocationLine(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(wd, "sub", "a.go")

	got := locationLine(editorleaf.Location{
		Path: inside,
		Pos:  editbuffer.RowsPos{RowIndex: 41, ColIndex: 3},
		Text: "x := f()",
	})
	if want := filepath.Join("sub", "a.go") + ":42: x := f()"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// No text: no trailing space. Outside the working directory: absolute.
	outside := filepath.Join(filepath.Dir(wd), "elsewhere", "b.go")
	got = locationLine(editorleaf.Location{Path: outside})
	if want := outside + ":1:"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
