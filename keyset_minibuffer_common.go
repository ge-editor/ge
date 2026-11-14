package main

import (
	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/keychord"
)

// Minibuffer is an Editorleaf with restricted semantics.
// Most editing keys are inherited. Each session binds the key that commits it
// (Enter for a one-line prompt; Alt+Enter in the multi-line search form, where
// Enter types a newline).

// Minibuffer の標準キーマッピング
func KeysetMinibufferCommon(km *keychord.RootNode, editor *editorleaf.Editorleaf) {
	KeysetEditorleafCommon(km, editor)
}
