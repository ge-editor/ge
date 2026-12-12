// ge/lsp_picker.go
//
// The list picker of references and the other language lists: a minibuffer
// in which the user types a filter, a popup menu listing what matches, Enter
// to choose. (Completion has its own, at the cursor: lsp_completion.go.)
// It is built like the buffer switcher (C-x C-b), and cancelling (C-g) is
// handled by the same machinery as there.

package main

import (
	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/utils"
)

// maxPickerRows bounds the list; typing narrows it further.
const maxPickerRows = 200

// pickFromList lets the user choose one of lines. The text typed in the
// minibuffer, which starts as initial, keeps the lines whose filterTexts
// entry matches it (utils.MatchRank: every word of it, whole, at the start of
// a word, anywhere or by the initials of the words; case-insensitively, as in
// the other pickers), the better matches first. choose is called with the
// index of the chosen line in lines, and not at all if the user cancels.
//
// filterTexts and lines must have the same length.
func pickFromList(prompt, initial string, filterTexts, lines []string, choose func(index int)) {
	mb := editorleaf.MinibufferManager()
	if mb.IsActive() {
		return
	}
	pm := manager.NewPopupmenuManager()

	closeAll := func() {
		mb.Close()
		pm.Close()
	}

	// shown[i] is the index in lines of the i-th row of the popup menu.
	var shown []int

	updateItems := func(filter string) []string {
		shown = utils.RankIndexes(len(lines), maxPickerRows, func(i int) int {
			return utils.MatchRank(filterTexts[i], filter)
		})
		rows := make([]string, len(shown))
		for k, i := range shown {
			rows[k] = lines[i]
		}
		return rows
	}

	bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
		km.Bind("Enter").Do(func() {
			index, _ := pm.GetItem()
			if index < 0 || index >= len(shown) {
				return
			}
			chosen := shown[index]
			closeAll()
			choose(chosen)
		})
	}

	// The key map of the minibuffer is where the popup menu's keys are
	// bound, as in the other pickers.
	pmSession := popupmenu.NewSession([]string{}, nil)
	pm.Start(pmSession)

	mbSession := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		pm.SetItems(updateItems(initial)) // here, need first layout drawing.

		KeysetMinibufferCommon(km, miniEditor)
		bindPmKeymap(km, pm)
	})
	mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
		bytes, _, _ := mb.GetBytes()
		pm.SetItems(updateItems(string(bytes)))
	})

	mb.SetBytes([]byte(initial))
}

// lspListPicker implements editorleaf.ListPicker: choose one line of a list,
// filtered by typing.
func lspListPicker(title string, lines []string, accept func(index int)) {
	pickFromList(title, "", lines, lines, accept)
}
