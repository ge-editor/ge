package main

import (
	"strings"
	"testing"
)

func TestWithStateMarks(t *testing.T) {
	marks := []string{"--", "DD", "%%"}
	got := withStateMarks(marks, []string{"a.go  ~/x", "b.go  ~/y", "c"})
	want := []string{
		"-- a.go  ~/x",
		"DD b.go  ~/y",
		"%% c",
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
	if stateMarkWidth != 3 {
		t.Errorf("stateMarkWidth = %d, want 3", stateMarkWidth)
	}
}

func TestTruncWorkspaceLabel(t *testing.T) {
	// A display name with folders keeps the name and the folders next to it.
	got := truncWorkspaceLabel("very-long-folder/another-folder/x/ge", 12)
	if !strings.HasSuffix(got, "/x/ge") || textWidth(got) > 12 {
		t.Errorf("with folders: %q", got)
	}
	// A plain name keeps its head.
	got = truncWorkspaceLabel("a-very-long-workspace-name", 12)
	if !strings.HasPrefix(got, "a-very") || textWidth(got) > 12 {
		t.Errorf("plain: %q", got)
	}
	if got := truncWorkspaceLabel("a/ge", 12); got != "a/ge" {
		t.Errorf("short: %q", got)
	}
}
