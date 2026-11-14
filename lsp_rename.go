// ge/lsp_rename.go
//
// The confirmation of a rename: the user sees what is about to happen (how
// many edits in how many files, warnings, and one line per changed row) and
// chooses whether to go ahead.

package main

// lspPreviewPicker lists details under two choices, "apply" and "Cancel". Only
// choosing the apply line applies; choosing anything else, a detail line
// included, cancels. Typing filters the list as in the other pickers, so
// typing a file name narrows the details, and if that hides the apply line the
// only thing Enter can do is cancel: the safe default.
func lspPreviewPicker(title, applyLabel string, details []string, apply func()) {
	lines := make([]string, 0, len(details)+2)
	lines = append(lines, applyLabel, "Cancel")
	lines = append(lines, details...)

	pickFromList(title, "", lines, lines, func(i int) {
		if i == 0 {
			apply()
		}
	})
}
