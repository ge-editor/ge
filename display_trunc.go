package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// Helpers for the one-line items of the list popups (Mark list, recent-open,
// buffer list, workspace switch menu).
// Widths are screen cells (utils.RuneWidth), so Japanese text counts as two.

func textWidth(s string) int { return utils.WidthOnScreen([]byte(s)) }

// truncRight keeps the head of s: "long-file-na..." (the whole s if it fits).
func truncRight(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if textWidth(s) <= maxW {
		return s
	}
	if maxW <= theme.Ellipsis_WIDTH {
		return strings.Repeat(".", maxW)
	}
	limit := maxW - theme.Ellipsis_WIDTH
	w := 0
	var b strings.Builder
	for _, r := range s {
		rw := utils.RuneWidth(r)
		if w+rw > limit {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + string(theme.Ellipsis)
}

// truncLeft keeps the tail of s: ".../src/main" (for paths).
func truncLeft(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if textWidth(s) <= maxW {
		return s
	}
	if maxW <= theme.Ellipsis_WIDTH {
		return strings.Repeat(".", maxW)
	}
	limit := maxW - theme.Ellipsis_WIDTH
	rs := []rune(s)
	w := 0
	i := len(rs)
	for i > 0 {
		rw := utils.RuneWidth(rs[i-1])
		if w+rw > limit {
			break
		}
		w += rw
		i--
	}
	return string(theme.Ellipsis) + string(rs[i:])
}

// padRight pads s with spaces to w cells (s is left as it is when wider).
func padRight(s string, w int) string {
	if sw := textWidth(s); sw < w {
		return s + strings.Repeat(" ", w-sw)
	}
	return s
}

// popupTextWidth is the width the text of a popup item may take: the screen
// without the frame, and not more than is comfortable to read.
func popupTextWidth() int {
	w, _ := screen.Get().Size()
	return min(max(w-6, 40), 140)
}

// displayDir shows the home directory as "~".
func displayDir(dir, home string) string {
	if home != "" && (dir == home || strings.HasPrefix(dir, home+string(filepath.Separator))) {
		return "~" + dir[len(home):]
	}
	return dir
}

// recentLines formats the paths of recent-open as "file name  directory",
// the names in one column. A long name is cut at its end, a long directory at
// its beginning (the end of a path is what tells).
func recentLines(paths []string, width int) []string {
	names := make([]string, len(paths))
	dirs := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
		dirs[i] = filepath.Dir(p)
	}
	return nameDirLines(names, dirs, width)
}

// nameDirLines formats rows as "name  directory" with the names in one
// column; it is the layout shared by recent-open and the buffer list
// (C-x C-b). names[i] and dirs[i] are the two parts of row i. A row whose
// directory is empty (a buffer that has no file) is just its name.
func nameDirLines(names, dirs []string, width int) []string {
	const maxName = 32
	home, _ := os.UserHomeDir()

	cut := make([]string, len(names))
	nameW := 0
	for i, n := range names {
		cut[i] = truncRight(n, maxName)
		nameW = max(nameW, textWidth(cut[i]))
	}
	dirW := max(width-nameW-2, 10)

	lines := make([]string, len(names))
	for i := range names {
		if dirs[i] == "" {
			lines[i] = cut[i]
			continue
		}
		lines[i] = padRight(cut[i], nameW) + "  " + truncLeft(displayDir(dirs[i], home), dirW)
	}
	return lines
}

// workspaceMenuNameMax is the most cells of the workspace column of the
// switch menu (see workspaceLines).
const workspaceMenuNameMax = 32

// truncWorkspaceLabel cuts the display name of a workspace to maxW cells. A
// name with folders ("w1/x/ge", workspace.DisplayName) loses its head, so that
// the name and the folders next to it stay: ".../x/ge". A plain name keeps its
// head, as other names do.
func truncWorkspaceLabel(s string, maxW int) string {
	if strings.Contains(s, workspace.DisplaySeparator) {
		return truncLeft(s, maxW)
	}
	return truncRight(s, maxW)
}

// workspaceLines formats the rows of the workspace switch menu (C-x p) as
// "workspace  root tree": no title, no numbers and no separator, the two
// columns aligned by their width on the screen.
func workspaceLines(workspaces, rootTrees []string, width int) []string {
	const maxName = workspaceMenuNameMax

	cut := make([]string, len(workspaces))
	w1 := 0
	for i, w := range workspaces {
		cut[i] = truncRight(w, maxName)
		w1 = max(w1, textWidth(cut[i]))
	}
	w2 := max(width-w1-2, 10)

	lines := make([]string, len(workspaces))
	for i := range workspaces {
		lines[i] = padRight(cut[i], w1) + "  " + truncRight(rootTrees[i], w2)
	}
	return lines
}

// stateMarkWidth is the width a state mark takes at the head of a row,
// with the space after it.
const stateMarkWidth = 3

// withStateMarks puts marks[i] (editbuffer.StateMark, the same as the mode
// line shows: "--", "**", "%%", "%*", "R-", "R*", "DD") at the head of lines[i]. Give the
// lines stateMarkWidth less of the width.
func withStateMarks(marks, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = marks[i] + " " + l
	}
	return out
}
