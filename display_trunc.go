package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// Helpers for the one-line items of the list popups (Mark list, recent-open).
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
	const maxName = 32
	home, _ := os.UserHomeDir()

	names := make([]string, len(paths))
	nameW := 0
	for i, p := range paths {
		names[i] = truncRight(filepath.Base(p), maxName)
		nameW = max(nameW, textWidth(names[i]))
	}
	dirW := max(width-nameW-2, 10)

	lines := make([]string, len(paths))
	for i, p := range paths {
		lines[i] = padRight(names[i], nameW) + "  " + truncLeft(displayDir(filepath.Dir(p), home), dirW)
	}
	return lines
}
