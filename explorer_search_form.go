package main

import (
	"context"
	"strings"
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/explorerleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/keychord"
)

// The search / replace form of the explorer: the form of search_form.go, for
// the files of the workspace.
//
//	Options: □Replace, ▣Match Case, □Whole word, □Use Regex, Scope: current
//	Search: ...
//	Replace: ...       (only while Replace is on)
//
// The result is the tree of the Search mode of the explorer pane (dir, file,
// line). The form is the same as that of the editor, with these differences:
// the search runs on the files of the directories of the scope, only the
// first line of Search is searched, and a replace asks for confirmation in
// the minibuffer, so the form is closed first.
//
// Keys of the form (the others are the editing keys of the minibuffer):
//
//	Tab, Shift+Tab  move the focus: Search -> Replace (while Replace is on)
//	                -> the row of options -> Search (Shift+Tab: the other way)
//	Enter, Ctrl+J   type a newline
//	Ctrl+S/R        next / previous matching line of the tree
//	Alt+Enter       Replace on: replace the matches of the selected row
//	                (a directory, a file or a line) and the rows below it
//	Alt+a           Replace on: replace all matches of the result
//	Alt+p/n         older / newer text of the history of this field
//	Ctrl+G          close the form; the result tree stays, and the keys go to it
//
// The form opens as it was left: the texts of its fields, Replace on or off,
// and the conditions (lastExplorerSearchForm, lastExplorerSearchConditions).
//
// The row of options (Replace, Match Case, Whole word, Use Regex, Scope):
// with the focus on it, Left/Right (C-b/C-f) choose an option and Space
// switches it. Scope: current workspace / all workspaces.

// The conditions are kept for the next search of the explorer.
var lastExplorerSearchConditions struct {
	matchCase, wholeWord, regex bool
}

// lastExplorerSearchForm is the state of the search form of the explorer
// (see searchFormState).
var lastExplorerSearchForm searchFormState

// startExplorerSearch is what Ctrl+S calls in the explorer: it shows the
// Search mode and opens the form.
func startExplorerSearch(ex *explorerleaf.ExplorerLeaf) {
	ex.SetMode("Search") // opens the form too, when the mode changes
	startExplorerSearchForm(ex)
}

func startExplorerSearchForm(ex *explorerleaf.ExplorerLeaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}
	sm := ex.SearchMode()
	if sm == nil {
		return
	}

	cond := lastExplorerSearchConditions
	replace := lastExplorerSearchForm.replace
	var lastOpts explorerleaf.SearchOptions
	var debounce *time.Timer

	// The state of the running search. UI goroutine only.
	var cancel context.CancelFunc
	seq := 0

	options := func() explorerleaf.SearchOptions {
		return explorerleaf.SearchOptions{
			Text:        string(mb.FieldBytes(fieldSearch)),
			MatchCase:   cond.matchCase,
			WholeWord:   cond.wholeWord,
			Regex:       cond.regex,
			FilePattern: string(mb.FieldBytes(fieldPattern)),
		}
	}
	empty := func(o explorerleaf.SearchOptions) bool {
		first, _, _ := strings.Cut(o.Text, "\n")
		return strings.TrimSpace(first) == ""
	}

	// stop makes the running search obsolete: its result is dropped.
	stop := func() {
		seq++
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}

	// launch searches in the background and shows the result when it is
	// done, unless a newer search was started meanwhile.
	launch := func(o explorerleaf.SearchOptions) {
		stop()
		if empty(o) {
			sm.Clear()
			return
		}
		job, err := sm.Prepare(o)
		if err != nil {
			// Typing a regexp is mostly an invalid regexp. Keep the result
			// that is shown.
			gecore.Echo.AddText("Search: " + err.Error())
			return
		}
		ctx, c := context.WithCancel(context.Background())
		cancel = c
		mine := seq
		go func() {
			r := job(ctx)
			if ctx.Err() != nil {
				return
			}
			editorleaf.DispatchUI(func() {
				if mine != seq {
					return
				}
				sm.SetResult(r)
				switch {
				case r.Lines() == 0:
					gecore.Echo.AddText("No search results")
				case r.Cut():
					gecore.Echo.AddText(r.Summary())
				}
			})
		}()
	}

	// runSearch searches when the text or a condition changed. now: at once
	// instead of after the debounce time (a toggled condition).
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
			launch(o)
			return
		}
		// Run if there is no new input within 160 ms
		debounce = time.AfterFunc(160*time.Millisecond, func() {
			editorleaf.DispatchUI(func() { launch(o) })
		})
	}

	// syncSearch makes the result that of the form right now, before a
	// replace: it searches in this goroutine (at most five seconds).
	syncSearch := func() bool {
		if debounce != nil {
			debounce.Stop()
		}
		stop()
		o := options()
		lastOpts = o
		if empty(o) {
			sm.Clear()
			return false
		}
		job, err := sm.Prepare(o)
		if err != nil {
			gecore.Echo.AddText("Search: " + err.Error())
			return false
		}
		sm.SetResult(job(context.Background()))
		return true
	}

	// The history of the fields is that of the search form of the editor.
	history := searchHistory()
	var walkers [3]historyWalker
	var lastSearch, recordedSearch, recordedPattern string
	recordSearch := func(text string) {
		if text != "" && text != recordedSearch {
			recordedSearch = text
			addSearchHistory(history, searchHistoryOwner, text)
		}
		pattern := string(mb.FieldBytes(fieldPattern))
		if pattern != "" && pattern != recordedPattern {
			recordedPattern = pattern
			addSearchHistory(history, filePatternHistoryOwner, pattern)
		}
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
			lastExplorerSearchConditions = cond
			runSearch(true)
		}
	}

	// replaceIn replaces the matches of scope. The editor asks for the
	// confirmation in the minibuffer, so the form is closed first.
	replaceIn := func(scope string) {
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		addSearchHistory(history, replaceHistoryOwner, string(mb.FieldBytes(fieldReplace)))
		if !syncSearch() {
			return
		}
		with := string(mb.FieldBytes(fieldReplace))
		mb.Close()
		if err := ex.ReplaceInFiles(with, scope); err != nil {
			gecore.Echo.AddText(err.Error())
		}
	}

	// What the keys do. They work in the fields and in the row of options.
	nextResult := func() {
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		if place := sm.MoveResult(1); place != "" {
			gecore.Echo.AddText(place)
		}
	}
	prevResult := func() {
		recordSearch(string(mb.FieldBytes(fieldSearch)))
		if place := sm.MoveResult(-1); place != "" {
			gecore.Echo.AddText(place)
		}
	}
	// Alt+Enter: replace the matches of the selected row and the rows below
	// it. There is nothing to do while Replace is off (C-g closes the form).
	replaceNode := func() {
		if !replace {
			gecore.Echo.AddText("Replace is off (Tab to the options, Space on Replace)")
			return
		}
		replaceIn("node")
	}
	replaceAll := func() {
		if !replace {
			gecore.Echo.AddText("Replace is off (Tab to the options, Space on Replace)")
			return
		}
		replaceIn("all")
	}
	bindFormKeys := func(km *keychord.RootNode) {
		km.Bind("Ctrl+S").Do(nextResult)
		km.Bind("Ctrl+R").Do(prevResult)
		km.Bind("Alt+Enter").Do(replaceNode)
		km.Bind("Alt+a").Do(replaceAll)
	}

	// The row of options: Space switches the chosen one.
	row := &formOptionRow{opts: []formOption{
		{
			text: func() string { return checkbox(replace, "Replace") },
			toggle: func() {
				replace = !replace
				lastExplorerSearchForm.replace = replace
				mb.SetFieldHidden(fieldReplace, !replace)
				gecore.Echo.SetUsage(explorerSearchUsage(replace)...) // the keys differ
			},
		},
		{text: func() string { return checkbox(cond.matchCase, "Match Case") }, toggle: toggle(&cond.matchCase)},
		{text: func() string { return checkbox(cond.wholeWord, "Whole word") }, toggle: toggle(&cond.wholeWord)},
		{text: func() string { return checkbox(cond.regex, "Use Regex") }, toggle: toggle(&cond.regex)},
		{
			text: func() string { return "Scope: " + sm.Scope().String() },
			toggle: func() {
				// current -> workspaces -> all -> current: every kind
				// (all is every open workspace, the default one
				// included; workspaces leaves it out).
				// The kind is kept for the workspace until ge
				// quits: new panes start from it.
				explorerleaf.ApplyScope(sm, nextScope(sm.Scope()))
				lastOpts = explorerleaf.SearchOptions{} // search again, there
				runSearch(true)
			},
		},
	}}

	session := editorleaf.NewFormSession(
		[]string{"Search: ", "Replace: ", "File Pattern (+/-): "},
		func(field int, km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			KeysetMinibufferCommon(km, miniEditor)

			bindFormFocus(km, mb)
			bindFormKeys(km)

			// A newline is typed with Enter or C-j (C-j is in the common
			// keys); no indentation is added.
			km.Bind("Enter").Do(func() { miniEditor.InsertRune('\n') })

			km.Bind("Alt+p").Do(func() { recall(field, true) })
			km.Bind("Alt+n").Do(func() { recall(field, false) })
		},
	)
	session.OptionKeys = row.keys(mb, bindFormKeys)
	session.Usage = explorerSearchUsage(replace)
	session.Header = func() string { return row.header(mb.OptionFocused()) }
	session.SetHidden(fieldReplace, !replace)

	mb.Start(session, func(result keychord.KeyDispatchTransition) {
		if !mb.IsActive() {
			// The key closed the form: the fields are gone. The result tree
			// stays, and what was searched for is kept in the history.
			recordSearch(lastSearch)
			return
		}
		lastExplorerSearchForm.remember(mb, 3, replace)
		lastSearch = string(mb.FieldBytes(fieldSearch))
		runSearch(false)
	})

	// The form as it was left. The result tree that is shown is kept when it
	// is of the same search (its rows, where the selection is); otherwise
	// the text is searched for again.
	lastExplorerSearchForm.restore(mb, 3)
	lastSearch = string(mb.FieldBytes(fieldSearch))
	if o := options(); !empty(o) {
		if r := sm.Result(); r != nil && r.Options() == o {
			lastOpts = o
		} else {
			runSearch(true)
		}
	}
}

// explorerSearchUsage is what the echo line shows while the form is open
// (see the top of this file).
func explorerSearchUsage(replace bool) []string {
	if replace {
		return []string{
			"Replace",
			"Tab/S-Tab:field/options", "C-s/C-r:next/prev", "M-p/M-n:history",
			"Enter/C-j:newline", "Alt-Enter:replace the selected row", "Alt-a:replace all",
			"C-g:close",
		}
	}
	return []string{
		"Search",
		"Tab/S-Tab:field/options", "C-s/C-r:next/prev", "M-p/M-n:history",
		"Enter/C-j:newline",
		"C-g:close",
	}
}

// nextScope is the kind after k when the Scope option is switched:
// current -> workspaces -> all -> current.
func nextScope(k pathscope.Kind) pathscope.Kind {
	switch k {
	case pathscope.Current:
		return pathscope.Workspaces
	case pathscope.Workspaces:
		return pathscope.All
	}
	return pathscope.Current
}
