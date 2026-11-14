package main

import (
	"fmt"
	"strings"

	"github.com/ge-editor/gecore/pathscope"
)

// Mark mode and the PathScope.
//
// The text typed in the filter input of the Mark mode is one of:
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
