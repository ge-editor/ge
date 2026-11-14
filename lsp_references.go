// ge/lsp_references.go
//
// The user interface of references and other lists of locations: one line
// per location, "path:line: text", filtered by typing.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/editorleaf"
)

func lspLocationPicker(title string, locs []editorleaf.Location, accept func(editorleaf.Location)) {
	lines := make([]string, len(locs))
	for i, l := range locs {
		lines[i] = locationLine(l)
	}

	// The filter matches the whole line, so typing a file name or a piece
	// of the text narrows the list.
	pickFromList(title, "", lines, lines, func(i int) { accept(locs[i]) })
}

// locationLine is "path:line: text", with the line number counted from 1.
func locationLine(l editorleaf.Location) string {
	line := fmt.Sprintf("%s:%d:", displayPath(l.Path), l.Pos.RowIndex+1)
	if l.Text != "" {
		line += " " + l.Text
	}
	return line
}

// displayPath shortens path to one relative to the working directory when it
// lies below it.
func displayPath(path string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
	return path
}
