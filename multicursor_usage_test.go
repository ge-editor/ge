package main

import (
	"slices"
	"testing"
)

func TestMultiCursorUsageByPhase(t *testing.T) {
	defining := multiCursorUsage(false)
	finished := multiCursorUsage(true)

	if slices.Equal(defining, finished) {
		t.Fatal("the usage does not change with the phase")
	}
	for _, u := range [][]string{defining, finished} {
		if !slices.Contains(u, "C-g:quit") {
			t.Fatalf("no way out in the usage: %v", u)
		}
	}
	if !slices.Contains(defining, "Space:set/unset") || !slices.Contains(defining, "Enter:finish") {
		t.Fatalf("defining usage: %v", defining)
	}
}
