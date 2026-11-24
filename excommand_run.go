package main

import (
	"context"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
)

// runExCommand runs the command of editor that has the name, the way ESC x
// does, for a key that is a short way to a command. args are what follows the
// name when it is typed: the raw input of ESC x ("lsp-rename-symbol Foo") is
// accepted by the commands that read arguments, and so is the arguments alone.
// An error is said in the echo area.
func runExCommand(editor *editorleaf.Editorleaf, name string, args ...string) {
	cmd := excommand.Find(editor.Commands(), name)
	if cmd == nil {
		gecore.Echo.AddText(name + ": no such command")
		return
	}

	if _, err := cmd.Execute(context.Background(), args); err != nil {
		gecore.Echo.AddText(err.Error())
	}
}
