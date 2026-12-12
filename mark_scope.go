package main

import (
	"fmt"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/theme"
)

// The lists with a PathScope (the Mark list, recent-open) and their filter
// input.
//
// The text typed in the filter input of such a list is one of:
//
//	|name    a scope command: "|all", "|workspaces", "|current" (Enter applies
//	         it; the name may be shortened to "|a", "|w", "|c")
//	\|text   the text filter "|text": the backslash escapes the leading "|"
//	text     the text filter as typed
//
// A scope command is not a text filter: while it is typed the list is not
// filtered by text.

// scopeInputPrefix starts a scope command in the filter input.
const scopeInputPrefix = "|"

// parseMarkInput splits the text of the filter input. When isCommand is true,
// name is what follows the "|" and filter is empty; otherwise filter is the
// text filter.
func parseMarkInput(input string) (filter, name string, isCommand bool) {
	switch {
	case strings.HasPrefix(input, scopeInputPrefix):
		return "", input[len(scopeInputPrefix):], true
	case strings.HasPrefix(input, `\`+scopeInputPrefix):
		return input[1:], "", false
	}
	return input, "", false
}

// completeMarkScopeInput completes a scope command that has a unique
// candidate ("|c" -> "|current"). ok is false when input is not a scope
// command or nothing can be completed.
func completeMarkScopeInput(input string) (completed string, ok bool) {
	_, name, isCommand := parseMarkInput(input)
	if !isCommand {
		return "", false
	}
	kind, ok := pathscope.Complete(name)
	if !ok {
		return "", false
	}
	return scopeInputPrefix + string(kind), true
}

// markScopeCandidates lists the scope commands: "|all |workspaces |current".
func markScopeCandidates() string {
	var parts []string
	for _, k := range pathscope.Kinds() {
		parts = append(parts, scopeInputPrefix+string(k))
	}
	return strings.Join(parts, " ")
}

// markScopeStatus is the text shown in the echo line while the Mark mode is
// open: the scope, the number of marks in the scope and the number of all
// marks. While a scope command is being typed the candidates follow.
//
//	scope: current  12/48
//	scope: current  12/48  |all |workspaces |current
func markScopeStatus(kind pathscope.Kind, inScope, total int, typingCommand bool) string {
	s := fmt.Sprintf("scope: %s  %d/%d", kind, inScope, total)
	if typingCommand {
		s += "  " + markScopeCandidates()
	}
	return s
}

// listScope is the PathScope of one list shown in the minibuffer (the Mark
// list, recent-open): what the filter input does with a scope command, Tab
// and the state in the echo line. It starts from the kind of the current
// workspace for its feature (Workspace.Scope). A scope command changes it and
// keeps the kind for the workspace until ge quits (Workspace.SetSessionScope):
// the list opens with it again. It is never written to the workspace file.
type listScope struct {
	session *pathscope.Session
	feature pathscope.Feature
	w       *workspace.Workspace // the workspace the list was opened in; may be nil
	mb      *editorleaf.MinibufferManagerStruct
	notice  string // the error of a scope command, shown once in the echo line
}

func newListScope(f pathscope.Feature, mb *editorleaf.MinibufferManagerStruct) *listScope {
	s := &listScope{feature: f, mb: mb}
	if w := workspace.Current(); w != nil {
		s.w = w
		s.session = w.NewSession(f)
	} else {
		s.session = pathscope.NewSession(pathscope.All, nil)
	}
	return s
}

// Matcher tells which entries are in the scope now.
func (s *listScope) Matcher() *pathscope.Matcher { return s.session.Matcher() }

// input returns the text filter of the filter input, and whether a scope
// command is being typed (then there is no text filter).
func (s *listScope) input() (filter string, typingCommand bool) {
	bytes, _, _ := s.mb.GetBytes()
	filter, _, typingCommand = parseMarkInput(string(bytes))
	return filter, typingCommand
}

// showStatus shows the state of the list in the echo line (see
// markScopeStatus), and the error of the last scope command once. The echo
// text is cleared when it is drawn, so this runs at every update; not once
// the list is closed (the update also runs after the key that closed it).
func (s *listScope) showStatus(inScope, total int, typingCommand bool) {
	if !s.mb.IsActive() {
		return
	}
	gecore.Echo.SetText(markScopeStatus(s.session.Kind(), inScope, total, typingCommand))
	if s.notice != "" {
		gecore.Echo.AddText("⚠" + s.notice).WithStyle(theme.ColorEchoRed)
		s.notice = ""
	}
}

// apply runs the filter input as a scope command when it is one, and reports
// whether it was: then Enter must not open the selected entry. The kind is
// kept for the workspace until ge quits (see listScope). A command that
// changes the scope clears the input (the text filter starts again from
// empty); a wrong one leaves it as typed and shows the error. The list is
// rebuilt by the update that runs after every key.
func (s *listScope) apply() bool {
	bytes, _, _ := s.mb.GetBytes()
	_, name, isCommand := parseMarkInput(string(bytes))
	if !isCommand {
		return false
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return true // "|" alone only shows the candidates in the echo line
	}
	kind, err := pathscope.ParseKind(name)
	if err != nil {
		s.notice = err.Error()
		return true
	}
	s.session.Set(kind)
	if s.w != nil {
		s.w.SetSessionScope(s.feature, kind)
	}
	s.mb.SetStringAtEnd("")
	return true
}

// tab completes a scope command, and reports whether Tab was used by it
// (completed, or typed inside a scope command, where no tab character goes).
// Otherwise the caller inserts the tab as usual.
func (s *listScope) tab() bool {
	bytes, _, _ := s.mb.GetBytes()
	if completed, ok := completeMarkScopeInput(string(bytes)); ok {
		s.mb.SetStringAtEnd(completed)
		return true
	}
	_, _, typingCommand := parseMarkInput(string(bytes))
	return typingCommand
}
