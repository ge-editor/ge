package main

import (
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/keychord"
)

// formOption is one entry of the row of options of a search form.
type formOption struct {
	text   func() string // what is shown: "▣Match Case", "Scope: current"
	toggle func()        // Space
}

// formOptionRow is the "Options: ..." row below the fields of a search form.
// Tab moves the focus Search -> Replace -> Options -> Search (Shift+Tab the
// other way round). With the focus on the row, left / right (C-b / C-f) choose
// an option and Space switches it.
type formOptionRow struct {
	opts  []formOption
	index int // the chosen option
}

// header is the text of the header line; the chosen option is in [ ] while the
// row has the focus.
func (r *formOptionRow) header(focused bool) string {
	var b strings.Builder
	b.WriteString("Options: ")
	for i, o := range r.opts {
		if i > 0 {
			b.WriteString(", ")
		}
		t := o.text()
		if focused && i == r.index {
			t = "[" + t + "]"
		}
		b.WriteString(t)
	}
	return b.String()
}

func (r *formOptionRow) move(d int) {
	r.index = min(max(r.index+d, 0), len(r.opts)-1)
}

// bindFormFocus binds the keys that move the focus of a form: Tab and
// Shift+Tab (the terminal may report Shift+Tab as Backtab).
func bindFormFocus(km *keychord.RootNode, mb *editorleaf.MinibufferManagerStruct) {
	km.Bind("Tab").Do(mb.FocusNextField)
	km.Bind("Shift+Tab").Do(mb.FocusPrevField)
	km.Bind("Backtab").Do(mb.FocusPrevField)
}

// keys makes the keymap that is used while the row has the focus. bindMore
// adds the keys of the form that work there too (C-s / C-r, Alt+Enter, ...).
func (r *formOptionRow) keys(mb *editorleaf.MinibufferManagerStruct, bindMore func(km *keychord.RootNode)) *keychord.RootNode {
	km := keychord.NewRootNode()
	bindFormFocus(km, mb)

	km.Bind(" ").Do(func() { r.opts[r.index].toggle() })
	km.Bind("Left").Do(func() { r.move(-1) })
	km.Bind("Ctrl+B").Do(func() { r.move(-1) })
	km.Bind("Right").Do(func() { r.move(1) })
	km.Bind("Ctrl+F").Do(func() { r.move(1) })

	if bindMore != nil {
		bindMore(km)
	}
	return km
}
