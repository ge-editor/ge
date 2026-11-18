package main

import (
	"slices"
	"testing"
)

func TestSessionUsagesCanBeQuit(t *testing.T) {
	for name, usage := range map[string][]string{
		"mark list":      markListUsage(),
		"workspace menu": workspaceMenuUsage(),
	} {
		if len(usage) < 2 || !slices.Contains(usage, "C-g:quit") {
			t.Errorf("%s: %v", name, usage)
		}
	}
}

func TestSearchUsage(t *testing.T) {
	search, replace := searchUsage(false), searchUsage(true)
	for name, u := range map[string][]string{"search": search, "replace": replace} {
		if len(u) < 2 || !slices.Contains(u, "C-g:cancel") {
			t.Errorf("%s: %v", name, u)
		}
	}
	// What differs with Replace: the meaning of Alt-Enter, and Alt-a.
	if !slices.Contains(search, "Alt-Enter:finish") || slices.Contains(search, "Alt-a:replace all") {
		t.Errorf("search: %v", search)
	}
	if !slices.Contains(replace, "Alt-a:replace all") || slices.Contains(replace, "Alt-Enter:finish") {
		t.Errorf("replace: %v", replace)
	}
}
