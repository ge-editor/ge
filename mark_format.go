package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/mark"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/utils"
)

// The items of the Mark list (Alt+u):
//
//	[Workspace-name...] file-name... LineNumber text at the mark...
//
// The file name carries the name of the folder it is in ("ge/main.go"), and
// a file directly in the home directory is shown as "~/notes.txt"; see
// fileLabel. The columns are aligned; what is too long ends with "...". The
// text is what is at the mark now (see editorleaf.MarkTextCache), not the
// label that was stored when the mark was set.

const (
	markWorkspaceMax = 14 // cells of the workspace name
	markFileMax      = 40 // cells of the file name with its folder
	markTextMin      = 10 // the text keeps at least this much
)

// markRow is what is shown of one mark.
type markRow struct {
	workspace string
	file      string
	line      int // 1-based
	text      string
}

func newMarkRow(mk *mark.Mark, texts *editorleaf.MarkTextCache) markRow {
	// The ID is the stable reference; the stored name is the fallback (the
	// workspace may not be open, and may have been renamed since).
	ws := mk.WorkspaceName
	if mk.WorkspaceID != "" {
		if w := workspace.FindByID(mk.WorkspaceID); w != nil {
			ws = w.Name
		}
	}
	return markRow{
		workspace: ws,
		file:      fileLabel(mk.FilePath, userHome()),
		line:      mk.RowIndex + 1,
		text:      texts.Text(mk),
	}
}

// userHome is the home directory, or "" if it is not known.
func userHome() string {
	home, _ := os.UserHomeDir()
	return home
}

// fileLabel is how a file is named in a list: its name with the name of the
// folder one level up, "folder/name". A file directly in the home directory
// has "~/" instead of the folder name, and one directly in the root
// directory has "/". A path without a folder is only its name.
func fileLabel(path, home string) string {
	name := filepath.Base(path)
	dir := filepath.Dir(path)
	switch {
	case home != "" && filepath.Clean(dir) == filepath.Clean(home):
		return "~/" + name
	case dir == "." || dir == "":
		return name
	case dir == string(filepath.Separator) || dir == filepath.VolumeName(dir)+string(filepath.Separator):
		return string(filepath.Separator) + name
	}
	return filepath.Base(dir) + "/" + name
}

// filterText is what the text filter of the Mark list is applied to.
func (r markRow) filterText() string {
	return r.workspace + " " + r.file + " " + utils.RemoveSymbols(r.text)
}

// formatMarkItems formats the rows of mks (in this order) for a popup width
// of width cells.
func formatMarkItems(mks []*mark.Mark, rows map[*mark.Mark]markRow, width int) []string {
	wsCols := make([]string, len(mks))
	fileCols := make([]string, len(mks))
	var wsW, fileW, maxLine int
	for i, mk := range mks {
		r := rows[mk]
		name := r.workspace
		if name == "" {
			name = "-"
		}
		wsCols[i] = "[" + truncRight(name, markWorkspaceMax) + "]"
		fileCols[i] = truncRight(r.file, markFileMax)
		wsW = max(wsW, textWidth(wsCols[i]))
		fileW = max(fileW, textWidth(fileCols[i]))
		maxLine = max(maxLine, r.line)
	}
	lineW := len(fmt.Sprint(maxLine))

	// "ws file line text": three separators
	textW := max(width-wsW-fileW-lineW-3, markTextMin)

	items := make([]string, len(mks))
	for i, mk := range mks {
		r := rows[mk]
		items[i] = fmt.Sprintf("%s %s %*d %s",
			padRight(wsCols[i], wsW),
			padRight(fileCols[i], fileW),
			lineW, r.line,
			truncRight(r.text, textW))
	}
	return items
}
