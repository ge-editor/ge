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
// the search runs on the files of the directories of the scope, Enter types a
// newline but only the first line of Search is searched, and a replace asks
// for confirmation in the minibuffer, so the form is closed first.
//
// Keys of the form (the others are the editing keys of the minibuffer):
//
//	Tab          move to the other field
//	Alt+r/c/w/x  toggle Replace / Match Case / Whole word / Use Regex
//	Alt+s        toggle the scope: current workspace / all workspaces
//	Ctrl+S/R     next / previous matching line of the tree
//	Alt+Enter    search only: finish (the results stay)
//	             Replace on: replace the matches of the selected row
//	             (a directory, a file or a line) and the rows below it
//	Alt+a        Replace on: replace all matches of the result
//	Alt+p/n      older / newer text of the history of this field
//	Ctrl+G       close the form; the result tree stays, and the keys go to it

// The conditions are kept for the next search of the explorer.
var lastExplorerSearchConditions struct {
	matchCase, wholeWord, regex bool
}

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
	replace := false
	var lastOpts explorerleaf.SearchOptions
	var debounce *time.Timer

	// The state of the running search. UI goroutine only.
	var cancel context.CancelFunc
	seq := 0

	options := func() explorerleaf.SearchOptions {
		return explorerleaf.SearchOptions{
			Text:      string(mb.FieldBytes(fieldSearch)),
			MatchCase: cond.matchCase,
			WholeWord: cond.wholeWord,
			Regex:     cond.regex,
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
		// 160ミリ秒以内に新しい入力がなければ実行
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
	var walkers [2]historyWalker
	var lastSearch, recordedSearch string
	recordSearch := func(text string) {
		if text == "" || text == recordedSearch {
			return // do not write the file at every C-s
		}
		recordedSearch = text
		addSearchHistory(history, searchHistoryOwner, text)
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

	session := editorleaf.NewFormSession(
		[]string{"Search: ", "Replace: "},
		func(field int, km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			KeysetMinibufferCommon(km, miniEditor)

			km.Bind("Tab").Do(mb.FocusNextField)

			km.Bind("Alt+c").Do(toggle(&cond.matchCase))
			km.Bind("Alt+w").Do(toggle(&cond.wholeWord))
			km.Bind("Alt+x").Do(toggle(&cond.regex))
			km.Bind("Alt+r").Do(func() {
				replace = !replace
				mb.SetFieldHidden(fieldReplace, !replace)
				gecore.Echo.SetUsage(explorerSearchUsage(replace)...) // the keys differ
			})
			km.Bind("Alt+s").Do(func() {
				if sm.Scope() == pathscope.Current {
					sm.SetScope(pathscope.Workspaces)
				} else {
					sm.SetScope(pathscope.Current)
				}
				lastOpts = explorerleaf.SearchOptions{} // search again, there
				runSearch(true)
			})

			km.Bind("Ctrl+S").Do(func() {
				recordSearch(string(mb.FieldBytes(fieldSearch)))
				if place := sm.MoveResult(1); place != "" {
					gecore.Echo.AddText(place)
				}
			})
			km.Bind("Ctrl+R").Do(func() {
				recordSearch(string(mb.FieldBytes(fieldSearch)))
				if place := sm.MoveResult(-1); place != "" {
					gecore.Echo.AddText(place)
				}
			})

			km.Bind("Alt+p").Do(func() { recall(field, true) })
			km.Bind("Alt+n").Do(func() { recall(field, false) })

			km.Bind("Alt+Enter").Do(func() {
				if !replace {
					recordSearch(string(mb.FieldBytes(fieldSearch)))
					mb.Close()
					return
				}
				replaceIn("node")
			})
			km.Bind("Alt+a").Do(func() {
				if !replace {
					gecore.Echo.AddText("Replace is off (Alt+r)")
					return
				}
				replaceIn("all")
			})
		},
	)
	session.Usage = explorerSearchUsage(false)
	session.Header = func() string {
		return "Options: " + checkbox(replace, "Replace") +
			", " + checkbox(cond.matchCase, "Match Case") +
			", " + checkbox(cond.wholeWord, "Whole word") +
			", " + checkbox(cond.regex, "Use Regex") +
			", Scope: " + sm.Scope().String()
	}
	session.SetHidden(fieldReplace, true)

	mb.Start(session, func(result keychord.KeyDispatchTransition) {
		if !mb.IsActive() {
			// The key closed the form: the fields are gone. The result tree
			// stays, and what was searched for is kept in the history.
			recordSearch(lastSearch)
			return
		}
		lastSearch = string(mb.FieldBytes(fieldSearch))
		runSearch(false)
	})
}

// explorerSearchUsage is what the echo line shows while the form is open
// (see the top of this file).
func explorerSearchUsage(replace bool) []string {
	if replace {
		return []string{
			"Replace",
			"Tab:other field", "Alt-Enter:replace the selected row", "Alt-a:replace all",
			"C-s/C-r:next/prev", "M-p/M-n:history",
			"Alt-c/w/x:case/word/regex", "Alt-s:scope", "Alt-r:search only",
			"C-g:close",
		}
	}
	return []string{
		"Search",
		"C-s/C-r:next/prev", "Alt-Enter:finish", "M-p/M-n:history",
		"Alt-c/w/x:case/word/regex", "Alt-s:scope", "Alt-r:replace",
		"C-g:close",
	}
}
