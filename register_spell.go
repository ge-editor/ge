//go:build hunspell

package main

// Linking this package registers the spell checker engine (libhunspell, called
// through cgo) into editorleaf/spell. See language/spell.
//
// Like tree-sitter it is opt-in, so that a plain `go build .` needs no C
// compiler and no libhunspell. It needs the headers and pkg-config file of
// Hunspell (Debian/Ubuntu: libhunspell-dev, Fedora: hunspell-devel,
// Homebrew: hunspell):
//
//	go build -tags hunspell .
//	go build -tags "cts hunspell" .   (with tree-sitter)
import _ "github.com/ge-editor/language/spell"
