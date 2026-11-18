package main

import (
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/search"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/keychord"
)

// The search / replace form of the minibuffer:
//
//	Options: □Replace, ▣Match Case, □Whole word, □Use Regex
//	Search: ...        (several rows allowed)
//	Replace: ...       (only while Replace is on)
//
// Keys of the form (the others are the editing keys of the minibuffer; Enter
// types a newline):
//
//	Tab        move to the other field
//	Alt+r/c/w/x  toggle Replace / Match Case / Whole word / Use Regex
//	Ctrl+S/R   next / previous result
//	Alt+Enter  search only: finish (the results stay)
//	           Replace on: replace this result and go to the next one
//	Alt+a      Replace on: replace all results (one undo step), then finish

const (
	fieldSearch  = 0
	fieldReplace = 1
)

// The conditions are kept for the next search.
var lastSearchConditions struct {
	matchCase, wholeWord, regex bool
}

func checkbox(on bool, label string) string {
	if on {
		return "▣" + label
	}
	return "□" + label
}

// startSearch is what Ctrl+S calls. If results of earlier search modes stay,
// it asks whether to clear them first: without clearing, the new results
// overlap the old ones (they are shown together and cannot be told apart).
func startSearch(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}
	if !editor.HasSearchResults() {
		startSearchForm(editor)
		return
	}

	session := editorleaf.NewSession(
		"初期化するか？(しないと重なる)[y/n]: ",
		func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
				switch ev.Str() {
				case "y", "Y":
					editor.ClearSearch()
					mb.Close()
					startSearchForm(editor)
				case "n", "N":
					mb.Close()
					startSearchForm(editor)
				}
				// Any other key is ignored; Ctrl+G cancels as always.
				return "", keychord.DispatchExecuted
			})
		},
	)
	session.Usage = []string{"Search", "y:clear the results first", "n:keep them", "C-g:cancel"}
	mb.Start(session, func(result keychord.KeyDispatchTransition) {})
}

func startSearchForm(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		// すでに minibuffer がアクティブなら何もしない
		return
	}

	// 新しい検索モード (新しい世代の検索結果) を始める
	editor.BeginSearch()

	cond := lastSearchConditions
	replace := false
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
		// 160ミリ秒以内に新しい入力がなければ実行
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

	toggle := func(b *bool) func() {
		return func() {
			*b = !*b
			lastSearchConditions = cond
			runSearch(true)
		}
	}

	session := editorleaf.NewFormSession(
		[]string{"Search: ", "Replace: "},
		func(field int, km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			// 最初にデフォルトキーをマッピングする
			KeysetMinibufferCommon(km, miniEditor)

			// このセッション専用のキーをマッピングする
			km.Bind("Tab").Do(mb.FocusNextField)

			km.Bind("Alt+c").Do(toggle(&cond.matchCase))
			km.Bind("Alt+w").Do(toggle(&cond.wholeWord)) // Alt+w (copy) is not needed here
			km.Bind("Alt+x").Do(toggle(&cond.regex))
			km.Bind("Alt+r").Do(func() {
				replace = !replace
				mb.SetFieldHidden(fieldReplace, !replace)
				gecore.Echo.SetUsage(searchUsage(replace)...) // the keys differ
			})

			km.Bind("Ctrl+S").Do(editor.MoveNextFoundWord)
			km.Bind("Ctrl+R").Do(editor.MovePrevFoundWord)

			km.Bind("Alt+Enter").Do(func() {
				if !replace {
					mb.Close()
					return
				}
				syncSearch()
				editor.ReplaceCurrent(string(mb.FieldBytes(fieldReplace)), cond.regex)
			})
			km.Bind("Alt+a").Do(func() {
				if !replace {
					gecore.Echo.AddText("Replace is off (Alt+r)")
					return
				}
				syncSearch()
				if editor.ReplaceAll(string(mb.FieldBytes(fieldReplace)), cond.regex) > 0 {
					mb.Close()
				}
			})
		},
	)
	session.Usage = searchUsage(false)
	session.Header = func() string {
		return "Options: " + checkbox(replace, "Replace") +
			", " + checkbox(cond.matchCase, "Match Case") +
			", " + checkbox(cond.wholeWord, "Whole word") +
			", " + checkbox(cond.regex, "Use Regex")
	}
	session.SetHidden(fieldReplace, true)

	mb.Start(session, func(result keychord.KeyDispatchTransition) {
		if !mb.IsActive() {
			// The key closed the form: the fields are gone, and an empty
			// text must not remove the results.
			return
		}
		runSearch(false)
	})
}

// searchUsage is what the echo line shows while the search form is open: the
// keys of the form (see the top of this file). Alt+Enter and Alt+a depend on
// Replace, so the usage is set again when Replace is toggled.
func searchUsage(replace bool) []string {
	if replace {
		return []string{
			"Replace",
			"Tab:other field", "Alt-Enter:replace this and go on", "Alt-a:replace all",
			"C-s/C-r:next/prev", "Enter:newline",
			"Alt-c/w/x:case/word/regex", "Alt-r:search only",
			"C-g:cancel",
		}
	}
	return []string{
		"Search",
		"C-s/C-r:next/prev", "Alt-Enter:finish", "Enter:newline",
		"Alt-c/w/x:case/word/regex", "Alt-r:replace",
		"C-g:cancel",
	}
}
