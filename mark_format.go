package main

import (
	"fmt"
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
// The columns are aligned; what is too long ends with "...". The text is what
// is at the mark now (see editorleaf.MarkTextCache), not the label that was
// stored when the mark was set.

const (
	markWorkspaceMax = 14 // cells of the workspace name
	markFileMax      = 28 // cells of the file name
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
		file:      filepath.Base(mk.FilePath),
		line:      mk.RowIndex + 1,
		text:      texts.Text(mk),
	}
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
