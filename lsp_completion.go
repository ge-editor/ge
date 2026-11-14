// ge/lsp_completion.go
//
// The user interface of completion: choosing among the candidates the
// language server returned. editorleaf asks for the candidates and applies
// the chosen one (ESC x lsp-completion); this file only presents the list, with the
// picker shared with references (lsp_picker.go).

package main

import (
	"fmt"

	"github.com/ge-editor/editorleaf"
)

func lspCompletionPicker(prefix string, items []editorleaf.CompletionItem, accept func(editorleaf.CompletionItem)) {
	filters := make([]string, len(items))
	lines := make([]string, len(items))
	for i, it := range items {
		filters[i] = it.Filter
		if filters[i] == "" {
			filters[i] = it.Label
		}
		lines[i] = completionLine(it)
	}

	// Start with what the user has already typed: the list is narrowed to
	// the candidates for it, and further typing narrows it more.
	pickFromList("Complete: ", prefix, filters, lines, func(i int) { accept(items[i]) })
}

// completionLine is one line of the list: the label, then what kind of thing
// it is and its detail (a signature, a type), when there is any.
func completionLine(it editorleaf.CompletionItem) string {
	switch {
	case it.Kind != "" && it.Detail != "":
		return fmt.Sprintf("%s  %s  %s", it.Label, it.Kind, it.Detail)
	case it.Kind != "":
		return fmt.Sprintf("%s  %s", it.Label, it.Kind)
	case it.Detail != "":
		return fmt.Sprintf("%s  %s", it.Label, it.Detail)
	}
	return it.Label
}
