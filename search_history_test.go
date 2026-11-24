package main

import (
	"reflect"
	"testing"

	"github.com/ge-editor/gecore/excommand"
)

func newTestSearchHistory(t *testing.T) *excommand.History {
	t.Helper()
	h, err := excommand.LoadHistory("", 50) // in memory only
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestSearchHistoryTexts(t *testing.T) {
	h := newTestSearchHistory(t)

	addSearchHistory(h, searchHistoryOwner, "foo")
	addSearchHistory(h, searchHistoryOwner, "bar")
	addSearchHistory(h, replaceHistoryOwner, "baz")
	addSearchHistory(h, searchHistoryOwner, "foo") // the newest again, once
	addSearchHistory(h, searchHistoryOwner, "")    // not recorded

	if got, want := searchHistoryTexts(h, searchHistoryOwner), []string{"foo", "bar"}; !reflect.DeepEqual(got, want) {
		t.Errorf("search: got %q, want %q", got, want)
	}
	if got, want := searchHistoryTexts(h, replaceHistoryOwner), []string{"baz"}; !reflect.DeepEqual(got, want) {
		t.Errorf("replace: got %q, want %q", got, want)
	}
}

// Blanks at the ends, newlines, an empty replacement and Japanese text are
// kept as they are.
func TestSearchHistoryKeepsText(t *testing.T) {
	h := newTestSearchHistory(t)

	texts := []string{"  indent", "a\nb", "日本語\t(x)"}
	for _, s := range texts {
		addSearchHistory(h, searchHistoryOwner, s)
	}
	addSearchHistory(h, replaceHistoryOwner, "") // replace with nothing

	got := searchHistoryTexts(h, searchHistoryOwner)
	want := []string{"日本語\t(x)", "a\nb", "  indent"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("search: got %q, want %q", got, want)
	}
	if got, want := searchHistoryTexts(h, replaceHistoryOwner), []string{""}; !reflect.DeepEqual(got, want) {
		t.Errorf("replace: got %q, want %q", got, want)
	}
}

func TestHistoryWalker(t *testing.T) {
	list := []string{"c", "b", "a"} // newest first
	load := func() []string { return list }

	var w historyWalker
	if _, ok := w.newer(); ok {
		t.Error("newer before a walk must not move")
	}

	steps := []struct {
		older bool
		want  string
		ok    bool
	}{
		{true, "c", true},
		{true, "b", true},
		{true, "a", true},
		{true, "", false}, // no older
		{false, "b", true},
		{false, "c", true},
		{false, "draft", true}, // back to what was typed
		{false, "", false},
	}
	for i, s := range steps {
		var got string
		var ok bool
		if s.older {
			got, ok = w.older("draft", load)
		} else {
			got, ok = w.newer()
		}
		if got != s.want || ok != s.ok {
			t.Fatalf("step %d: got (%q, %v), want (%q, %v)", i, got, ok, s.want, s.ok)
		}
	}

	// An empty history has nothing older.
	var e historyWalker
	if _, ok := e.older("x", func() []string { return nil }); ok {
		t.Error("an empty history has no older text")
	}
}
