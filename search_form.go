package main

import (
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/search"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/keychord"
)

// The search / replace form of the minibuffer:
//
//	Options: □Replace, ▣Match Case, □Whole word, □Use Regex, Initialize
//	Search: ...        (several rows allowed)
//	Replace: ...       (only while Replace is on)
//
// Keys of the form (the others are the editing keys of the minibuffer):
//
//	Tab, Shift+Tab  move the focus: Search -> Replace (while Replace is on)
//	                -> the row of options -> Search (Shift+Tab: the other way)
//	Enter, Ctrl+J   type a newline
//	Ctrl+S/R        next / previous result
//	Alt+Enter       Replace on: replace this result and go to the next one
//	Alt+a           Replace on: replace all results (one undo step), then finish
//	Alt+p/n         older / newer text of the history of this field (what was
//	                searched for, what was replaced with; see search_history.go)
//	Ctrl+G          close the form; the results stay
//
// The row of options (Replace, Match Case, Whole word, Use Regex, Initialize):
// with the focus on it, Left/Right (C-b/C-f) choose an option and Space
// switches it; Initialize clears all the results of the search at once.

const (
	fieldSearch  = 0
	fieldReplace = 1
	fieldPattern = 2
)

// The conditions are kept for the next search.
var lastSearchConditions struct {
	matchCase, wholeWord, regex bool
}

// searchFormState is what a search form had when it was left: the texts of
// its fields and whether Replace was on. The form starts with it the next
// time (the conditions are kept apart, in lastSearchConditions).
type searchFormState struct {
	fields  [3]string // fieldSearch, fieldReplace, fieldPattern
	replace bool
}

// lastSearchForm is the state of the search form of the editor.
var lastSearchForm searchFormState

// remember records the first n fields of the open form and Replace. The
// fields cannot be read any more once the form is closed, so it is called
// after every key.
func (s *searchFormState) remember(mb *editorleaf.MinibufferManagerStruct, n int, replace bool) {
	for i := 0; i < n; i++ {
		s.fields[i] = string(mb.FieldBytes(i))
	}
	s.replace = replace
}

// restore writes the first n fields into the form that was just started, the
// cursor at the end of each.
func (s *searchFormState) restore(mb *editorleaf.MinibufferManagerStruct, n int) {
	for i := 0; i < n; i++ {
		if s.fields[i] != "" {
			mb.SetFieldStringAtEnd(i, s.fields[i])
		}
	}
}

func checkbox(on bool, label string) string {
	if on {
		return "▣" + label
	}
	return "□" + label
}

// startSearch is what Ctrl+S calls. The results of earlier search modes stay
// and the new results overlap them (BeginSearch tells so); the Initialize
// option of the form clears them.
func startSearch(editor *editorleaf.Editorleaf) {
	startSearchForm(editor)
}

func startSearchForm(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		// Do nothing if the minibuffer is already active
		return
	}

	// Start a new search mode (a new generation of search results)
	editor.BeginSearch()

	cond := lastSearchConditions
	replace := lastSearchForm.replace
	var lastOpts search.Options
	var debounce *time.Timer

	options := func() search.Options {
		return search.Options{
			Text:      string(mb.FieldBytes(fieldSearch)),
			MatchCase: cond.matchCase,
			WholeWord: cond.wholeWord,
			Regex:     cond.regex,
		}
	}

	// runSearch runs the search when the text or a condition changed. now: at
	// once instead of after the debounce time (a toggled condition).
	runSearch := func(now bool) {
		o := options()
		if o == lastOpts {
			return
		}
		lastOpts = o
		if debounce != nil {
			debounce.Stop()
		}
		if now {
			editor.SearchWith(o)
			return
		}
		// Run if there is no new input within 160 ms
		debounce = time.AfterFunc(160*time.Millisecond, func() {
			editor.SearchWith(o)
		})
	}

	// syncSearch makes the results those of the form right now, before a
	// replace (the debounce time may not have passed).
	syncSearch := func() {
		if debounce != nil {
			debounce.Stop()
		}
		lastOpts = options()
		editor.SearchNow(lastOpts)
	}

	// The history of the fields: M-p / M-n walk through it. What is searched
	// for is recorded when the text is used (a result is gone to, a replace is
	// done, the form is finished or closed) and, with it, what is replaced
	// with when it is used.
	history := searchHistory()
	var walkers [2]historyWalker
	var lastSearch, recordedSearch string
	recordSearch := func(text string) {
		if text == "" || text == recordedSearch {
			return // do not write the file at every C-s
		}
		recordedSearch = text
		addSearchHistory(history, searchHistoryOwner, text)
	}
	recordReplace := func() {
		addSearchHistory(history, replaceHistoryOwner, string(mb.FieldBytes(fieldReplace)))
	}
	recall := func(field int, older bool) {
		current := string(mb.FieldBytes(field))
		owner := historyOwnerOfField(field)
		var text string
		var ok bool
		if older {
			text, ok = walkers[field].older(current, func() []string { return searchHistoryTexts(history, owner) })
		} else {
			text, ok = walkers[field].newer()
		}
		if ok {
			mb.SetFieldStringAtEnd(field, text)
		} else if older {
			gecore.Echo.AddText("No older history")
		}
	}

	toggle := func(b *bool) func() {
		return func() {
			*b = !*b
			lastSearchConditions = cond
			runSearch(true)
		}
	}

	// What the keys do. They work in the fields and in the row of options.
	nextResult := func() {
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		editor.MoveNextFoundWord()
	}
	prevResult := func() {
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		editor.MovePrevFoundWord()
	}
	// Alt+Enter: replace this result and go to the next one. There is nothing
	// to do while Replace is off (C-g closes the form, the results stay).
	replaceThis := func() {
		if !replace {
			gecore.Echo.AddText("Replace is off (Tab to the options, Space on Replace)")
			return
		}
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		recordReplace()
		syncSearch()
		editor.ReplaceCurrent(string(mb.FieldBytes(fieldReplace)), cond.regex)
	}
	replaceAll := func() {
		if !replace {
			gecore.Echo.AddText("Replace is off (Tab to the options, Space on Replace)")
			return
		}
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		recordReplace()
		syncSearch()
		if editor.ReplaceAll(string(mb.FieldBytes(fieldReplace)), cond.regex) > 0 {
			mb.Close()
		}
	}
	bindFormKeys := func(km *keychord.RootNode) {
		km.Bind("Ctrl+S").Do(nextResult)
		km.Bind("Ctrl+R").Do(prevResult)
		km.Bind("Alt+Enter").Do(replaceThis)
		km.Bind("Alt+a").Do(replaceAll)
	}

	// The row of options: Space switches the chosen one.
	row := &formOptionRow{opts: []formOption{
		{
			text: func() string { return checkbox(replace, "Replace") },
			toggle: func() {
				replace = !replace
				lastSearchForm.replace = replace
				mb.SetFieldHidden(fieldReplace, !replace)
				gecore.Echo.SetUsage(searchUsage(replace)...) // the keys differ
			},
		},
		{text: func() string { return checkbox(cond.matchCase, "Match Case") }, toggle: toggle(&cond.matchCase)},
		{text: func() string { return checkbox(cond.wholeWord, "Whole word") }, toggle: toggle(&cond.wholeWord)},
		{text: func() string { return checkbox(cond.regex, "Use Regex") }, toggle: toggle(&cond.regex)},
		{
			// Not a condition: Space clears all the results at once (the
			// earlier ones too), and the text of the form is searched again.
			text: func() string { return "Initialize" },
			toggle: func() {
				editor.ClearSearch()
				lastOpts = search.Options{}
				runSearch(true)
				gecore.Echo.AddText("Search results initialized")
			},
		},
	}}

	session := editorleaf.NewFormSession(
		[]string{"Search: ", "Replace: "},
		func(field int, km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			// Map the default keys first
			KeysetMinibufferCommon(km, miniEditor)

			// Map the keys specific to this session
			bindFormFocus(km, mb)
			bindFormKeys(km)

			// A newline is typed with Enter or C-j (C-j is in the common
			// keys); no indentation is added to the text that is searched.
			km.Bind("Enter").Do(func() { miniEditor.InsertRune('\n') })

			// History of this field: M-p older, M-n newer.
			km.Bind("Alt+p").Do(func() { recall(field, true) })
			km.Bind("Alt+n").Do(func() { recall(field, false) })
		},
	)
	session.OptionKeys = row.keys(mb, bindFormKeys)
	session.Usage = searchUsage(replace)
	session.Header = func() string { return row.header(mb.OptionFocused()) }
	session.SetHidden(fieldReplace, !replace)

	mb.Start(session, func(result keychord.KeyDispatchTransition) {
		if !mb.IsActive() {
			// The key closed the form: the fields are gone, and an empty
			// text must not remove the results. What was searched for is
			// kept in the history.
			recordSearch(lastSearch)
			return
		}
		lastSearchForm.remember(mb, 2, replace)
		lastSearch = string(mb.FieldBytes(fieldSearch))
		runSearch(false)
	})

	// The form as it was left. Its text is searched for again at once; when
	// the last results of this view are of the same search, they are
	// refreshed instead of being overlapped by the same results.
	lastSearchForm.restore(mb, 2)
	lastSearch = string(mb.FieldBytes(fieldSearch))
	if lastSearch != "" {
		editor.ResumeSearch(options())
		runSearch(true)
	}
}

// searchUsage is what the echo line shows while the search form is open: the
// keys of the form (see the top of this file). Alt+Enter and Alt+a depend on
// Replace, so the usage is set again when Replace is toggled.
func searchUsage(replace bool) []string {
	if replace {
		return []string{
			"Replace",
			"Tab/S-Tab:field/options", "C-s/C-r:next/prev", "M-p/M-n:history",
			"Enter/C-j:newline", "Alt-Enter:replace this and go on", "Alt-a:replace all",
			"C-g:cancel",
		}
	}
	return []string{
		"Search",
		"Tab/S-Tab:field/options", "C-s/C-r:next/prev", "M-p/M-n:history",
		"Enter/C-j:newline",
		"C-g:cancel",
	}
}
