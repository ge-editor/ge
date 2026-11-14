package main

import (
	"testing"

	"github.com/ge-editor/gecore/pathscope"
)

func TestParseMarkInput(t *testing.T) {
	cases := []struct {
		in        string
		filter    string
		name      string
		isCommand bool
	}{
		{"", "", "", false},
		{"foo", "foo", "", false},
		{"|", "", "", true},
		{"|all", "", "all", true},
		{"|c", "", "c", true},
		{"|current ", "", "current ", true},
		{`\|foo`, "|foo", "", false}, // escaped: a text filter that starts with |
		{`\foo`, `\foo`, "", false},  // only \| is an escape
		{"a|b", "a|b", "", false},    // | in the middle is text
	}
	for _, c := range cases {
		filter, name, isCommand := parseMarkInput(c.in)
		if filter != c.filter || name != c.name || isCommand != c.isCommand {
			t.Errorf("parseMarkInput(%q) = (%q, %q, %v), want (%q, %q, %v)",
				c.in, filter, name, isCommand, c.filter, c.name, c.isCommand)
		}
	}
}

func TestCompleteMarkScopeInput(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"|a", "|all", true},
		{"|w", "|workspaces", true},
		{"|cu", "|current", true},
		{"|current", "|current", true},
		{"|", "", false},  // every kind matches
		{"|x", "", false}, // none matches
		{"foo", "", false},
		{`\|a`, "", false},
	}
	for _, c := range cases {
		got, ok := completeMarkScopeInput(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("completeMarkScopeInput(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestMarkScopeStatus(t *testing.T) {
	if got, want := markScopeStatus(pathscope.Current, 12, 48, false), "scope: current  12/48"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := markScopeStatus(pathscope.All, 0, 0, true), "scope: all  0/0  |all |workspaces |current"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
