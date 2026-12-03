package main

import (
	"path/filepath"
	"strconv"
	"sync"

	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gelog"
)

// The history of the search forms: searched text, replacement text, and
// explorer file patterns, each in its own list. M-p and M-n in a field bring
// the older and newer text of that list.
// It lives next to the ESC x history (state.StateDir, e.g.
// ~/.local/state/ge/search_history.json) and is loaded on first use.

const searchHistoryLimit = 200

// The owners of the entries: one list for each field of the form.
const (
	searchHistoryOwner      = "search"
	replaceHistoryOwner     = "replace"
	filePatternHistoryOwner = "file-pattern"
)

var searchHistory = sync.OnceValue(func() *excommand.History {
	path := ""
	if dir, err := state.StateDir(); err != nil {
		gelog.Error("search history: no state dir", "err", err)
	} else {
		path = filepath.Join(dir, "search_history.json")
	}

	h, err := excommand.LoadHistory(path, searchHistoryLimit)
	if err != nil {
		gelog.Error("search history: load", "path", path, "err", err)
	}
	return h
})

// historyOwnerOfField is the owner of the history of a field of the form.
func historyOwnerOfField(field int) string {
	if field == fieldPattern {
		return filePatternHistoryOwner
	}
	if field == fieldReplace {
		return replaceHistoryOwner
	}
	return searchHistoryOwner
}

// addSearchHistory records text as the newest entry of the list of owner.
// History keeps the text as it is typed. It trims blanks, so the text is
// stored quoted: spaces at its ends stay, and an empty replacement can be
// recorded too. A search for the empty text is not recorded.
func addSearchHistory(h *excommand.History, owner, text string) {
	if owner == searchHistoryOwner && text == "" {
		return
	}
	if err := h.Add(owner, strconv.Quote(text)); err != nil {
		gelog.Error("search history: save", "err", err)
	}
}

// searchHistoryTexts are the texts of the list of owner, newest first.
func searchHistoryTexts(h *excommand.History, owner string) []string {
	inputs := h.Inputs(func(o string) bool { return o == owner })
	texts := make([]string, 0, len(inputs))
	for _, in := range inputs {
		if t, err := strconv.Unquote(in); err == nil {
			texts = append(texts, t)
		}
	}
	return texts
}

// historyWalker goes through a list of texts with M-p (older) and M-n
// (newer), the way the ESC x prompt goes through its history. What was typed
// before the first M-p comes back when M-n goes past the newest entry.
type historyWalker struct {
	texts []string // newest first, as they were when the walk started
	index int      // of the text shown; -1: not walking (the draft is shown)
	draft string
	walks bool
}

// older returns the next older text. current is what the field holds, kept as
// the draft when the walk starts; load gives the list then.
func (w *historyWalker) older(current string, load func() []string) (string, bool) {
	if !w.walks {
		w.texts, w.draft, w.index, w.walks = load(), current, -1, true
	}
	if w.index+1 >= len(w.texts) {
		return "", false
	}
	w.index++
	return w.texts[w.index], true
}

// newer returns the next newer text, and at the end the draft.
func (w *historyWalker) newer() (string, bool) {
	if !w.walks || w.index < 0 {
		return "", false
	}
	w.index--
	if w.index < 0 {
		return w.draft, true
	}
	return w.texts[w.index], true
}

// reset ends the walk: the next M-p starts again from the newest.
func (w *historyWalker) reset() { *w = historyWalker{} }
