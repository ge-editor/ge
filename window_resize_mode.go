package main

import (
	"context"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/mode"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/keychord"
)

// windowResizeMode is the window size mode. C-c and an arrow key resize the
// active window (the names are those of Emacs) and enter the mode, in which
// the arrow keys alone go on resizing:
//
//	C-c <left>   shrink-window-horizontally   narrower
//	C-c <right>  enlarge-window-horizontally  wider
//	C-c <down>   shrink-window                shorter
//	C-c <up>     enlarge-window               taller
//
// Any other key leaves the mode, and is then handled as usual (see
// PassThrough). C-g leaves it too, as it does every mode.
//
// The window that is resized is the active one: its edge is moved on the
// nearest split of that direction, whichever side of the split it is on. The
// view operations mode (C-x w) moves the split itself instead.
type windowResizeMode struct {
	root *keychord.RootNode
}

func newWindowResizeMode() *windowResizeMode {
	m := &windowResizeMode{root: keychord.NewRootNode()}
	bindWindowResizeKeys(m.root)
	return m
}

// resizeActiveWindow makes the active window larger by one step (smaller if
// larger is false), in width if horizontal, else in height.
func resizeActiveWindow(horizontal, larger bool) {
	n := 1
	if !larger {
		n = -1
	}
	tree.GetActiveTree().StepResizeWindow(horizontal, n)
}

// windowResizeKeys are the keys that resize, and how. The same table is bound
// after C-c (to enter the mode) and in the mode.
var windowResizeKeys = []struct {
	key               string
	horizontal, large bool
}{
	{"Left", true, false},  // shrink-window-horizontally
	{"Right", true, true},  // enlarge-window-horizontally
	{"Down", false, false}, // shrink-window
	{"Up", false, true},    // enlarge-window
}

func bindWindowResizeKeys(root *keychord.RootNode) {
	for _, k := range windowResizeKeys {
		root.Bind(k.key).Do(func() { resizeActiveWindow(k.horizontal, k.large) })
	}
}

// bindWindowResizeEntry binds C-c and the arrow keys: the resizing, and
// entering the mode.
func bindWindowResizeEntry(root *keychord.RootNode) {
	for _, k := range windowResizeKeys {
		root.Bind("Ctrl+C", k.key).Do(func() {
			resizeActiveWindow(k.horizontal, k.large)
			if !modeManager.IsInMode() {
				modeManager.Push(newWindowResizeMode())
			}
		})
	}
}

// isPlainArrow reports whether ev is an arrow key without a modifier.
func isPlainArrow(ev tcell.EventKey) bool {
	if ev.Modifiers() != tcell.ModNone {
		return false
	}
	switch ev.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight:
		return true
	}
	return false
}

// PassThrough implements mode.PassThrough: every key but a plain arrow key
// leaves the mode and is handled as if the mode had not been there.
func (m *windowResizeMode) PassThrough(ev tcell.EventKey) bool {
	return !isPlainArrow(ev)
}

var _ mode.PassThrough = (*windowResizeMode)(nil)

// --- Mode interface ---

func (m *windowResizeMode) Name() string             { return "WindowResize" }
func (m *windowResizeMode) Keys() *keychord.RootNode { return m.root }
func (m *windowResizeMode) Draw(ctx context.Context) {}
func (m *windowResizeMode) CurrentMode() mode.Mode   { return m }

// WillEnter shows the usage in the echo line until the mode is left.
func (m *windowResizeMode) WillEnter() {
	m.root.Reset()
	gecore.Echo.SetUsage("WindowResize", "Arrows:resize", "other key:quit")
}

// WillExit clears the usage.
func (m *windowResizeMode) WillExit() { gecore.Echo.ClearUsage() }
