package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/mark"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/utils"
)

// The items of the Mark list (Alt+u):
//
//	[Workspace-name...] file-name... LineNumber text at the mark...
//
// The workspace is its display name ("a/ge" when two workspaces are named
// ge; see labelMarkWorkspaces).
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
	return markRow{
		workspace: markWorkspaceRef(mk).Name, // see labelMarkWorkspaces
		file:      fileLabel(mk.FilePath, userHome()),
		line:      mk.RowIndex + 1,
		text:      texts.Text(mk),
	}
}

// markWorkspaceRef is the workspace of mk by its name and file. The ID is the
// stable reference: an open workspace gives its name and file now. The stored
// ones are the fallback (the workspace may not be open, and may have been
// renamed since).
func markWorkspaceRef(mk *mark.Mark) workspace.NameRef {
	if mk.WorkspaceID != "" {
		if w := workspace.FindByID(mk.WorkspaceID); w != nil {
			return w.Ref()
		}
	}
	return workspace.NameRef{Name: mk.WorkspaceName, FilePath: mk.WorkspaceFilePath}
}

// labelMarkWorkspaces sets the workspace column of the rows of mks to the
// display name of the workspace (workspace.DisplayNames): "a/ge" and "b/ge"
// when two workspaces named ge are open or have marks in the list. The open
// workspaces take part even without marks, so that a workspace is shown as in
// the switch menu; a workspace that is not open is told apart by the file the
// mark remembers. The filter matches the display name.
func labelMarkWorkspaces(mks []*mark.Mark, rows map[*mark.Mark]markRow) {
	refs := workspace.OpenRefs()
	open := len(refs)
	for _, mk := range mks {
		refs = append(refs, markWorkspaceRef(mk))
	}
	names := workspace.DisplayNames(refs)
	for i, mk := range mks {
		r, ok := rows[mk]
		if !ok || r.workspace == "" {
			continue
		}
		r.workspace = names[open+i]
		rows[mk] = r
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

// matchRank tells how well the row matches the text typed in the filter
// input of the Mark list; a smaller rank is a better match, and -1 is no
// match. Every term (the words of filter separated by spaces) must match one
// of the columns, and the best of them counts:
//
//   - the text at the mark (what the row shows, symbols included: "err !=",
//     "func (")
//   - the file, as in Alt+p: its name, and "dir/name" with the folder above
//     it (quickOpenMatchRank)
//   - the name of the workspace
//   - the line number, when the term is the number
//
// A column matches a term as utils.MatchTermRank says: whole, at its start,
// at the start of a word, anywhere, or by the initials of its words; the
// characters that are only scattered in a column do not match.
func (r markRow) matchRank(filter string) int {
	line := fmt.Sprint(r.line)
	total := 0
	for _, term := range strings.Fields(filter) {
		best := -1
		better := func(rank int) {
			if rank >= 0 && (best < 0 || rank < best) {
				best = rank
			}
		}
		better(utils.MatchTermRank(r.text, term))
		better(quickOpenMatchRank(r.file, term))
		better(utils.MatchTermRank(r.workspace, term))
		if term == line {
			better(utils.MatchExact)
		}
		if best < 0 {
			return -1
		}
		total += best
	}
	return total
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
		wsCols[i] = "[" + truncWorkspaceLabel(name, markWorkspaceMax) + "]"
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
