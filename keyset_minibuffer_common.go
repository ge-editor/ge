package main

import (
	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/keychord"
)

// Minibuffer is an Editorleaf with restricted semantics.
// Most editing keys are inherited. Each session binds the key that commits it
// (Enter for a one-line prompt; Alt+Enter in the multi-line search form).
//
// A newline is typed with C-j (bound in KeysetEditorleafCommon) in every
// minibuffer. Enter does not type one, except in the fields of the search
// forms, which bind it themselves; a session that does not bind Enter gets
// the hint below.

// KeysetMinibufferCommon maps the standard minibuffer keys.
func KeysetMinibufferCommon(km *keychord.RootNode, editor *editorleaf.Editorleaf) {
	KeysetEditorleafCommon(km, editor)

	// Enter does not type a newline in the minibuffer (C-j does). The
	// sessions that commit with Enter bind it after this and replace it.
	km.Bind("Enter").Do(func() {
		gecore.Echo.AddText("Enter does not type a newline here (C-j: newline)")
	})
}
