package main

import "testing"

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
