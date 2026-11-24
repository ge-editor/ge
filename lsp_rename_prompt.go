package main

import (
	"context"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/keychord"
)

const lspRenameCommand = "lsp-rename-symbol"

// promptLspRename is F2: it checks that a rename can be done here (a language
// server, a file, a symbol at the cursor), asks for the new name in the
// minibuffer, starting from the name under the cursor, and then runs
// lsp-rename-symbol with it.
// The command does the rest (the language server, the list of what changes,
// the confirmation); it is the one that ESC x runs.
func promptLspRename(editor *editorleaf.Editorleaf) {
	// Say what cannot be done before asking for a name that would be lost.
	if reason := editor.RenameUnavailableReason(); reason != "" {
		gecore.Echo.AddText(reason)
		return
	}

	old := editor.IdentifierAtCursor()
	if old == "" {
		gecore.Echo.AddText("No symbol at the cursor")
		return
	}

	mb := editorleaf.MinibufferManager()

	session := editorleaf.NewSession("Rename symbol to: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			name := strings.TrimSpace(string(bytes))
			mb.Close()
			runLspRename(editor, old, name)
		})
	})
	mb.Start(session, nil)
	mb.SetString(old)
	mb.Editor().MoveCursorEndOfFile()
}

// runLspRename runs the lsp-rename-symbol command of editor for name.
func runLspRename(editor *editorleaf.Editorleaf, old, name string) {
	switch {
	case name == "":
		gecore.Echo.AddText("Rename cancelled: no name")
		return
	case name == old:
		gecore.Echo.AddText("Rename cancelled: the name is the same")
		return
	case strings.ContainsAny(name, " \t"):
		gecore.Echo.AddText("Usage: the new name is one word")
		return
	}

	cmd := excommand.Find(editor.Commands(), lspRenameCommand)
	if cmd == nil {
		gecore.Echo.AddText(lspRenameCommand + " is not available here")
		return
	}

	// The same input that ESC x gives: the command name and the name.
	if _, err := cmd.Execute(context.Background(), []string{lspRenameCommand + " " + name}); err != nil {
		gecore.Echo.AddText(err.Error())
	}
}
