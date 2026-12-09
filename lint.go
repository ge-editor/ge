// ge/lint.go
//
// Runs the checkers of the language modes that are not language servers
// (lint.Provider: `php -l` of PHP mode) and shows what they find with the
// diagnostics of the language servers.
//
// A buffer is checked when it is opened, after every save, and when its
// language mode changes; ESC x lint checks it at once. The checker reads the
// text of the buffer, not the file. Its result is dropped when the buffer was
// edited meanwhile (the positions would be wrong); the next save checks
// again. Its items are kept apart from those of the language server
// (diagnostic.SetFrom), so neither replaces the other.
//
// Everything here runs on the UI goroutine, except the checker itself.

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
	"github.com/ge-editor/editorleaf/diagnostic"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/language/lint"
	"github.com/ge-editor/theme"
)

// lintProducer is the name of the lint items in package diagnostic.
const lintProducer = "lint"

// lintTimeout bounds one run of a checker.
const lintTimeout = 10 * time.Second

// lintBuffer is what is kept of a buffer for the checkers.
type lintBuffer struct {
	remove func()             // takes the listeners off the buffer
	cancel context.CancelFunc // of the run in progress, or nil
	gen    uint64             // of the last run started; older results are dropped
}

var (
	lintBuffers = map[*editbuffer.EditBuffer]*lintBuffer{}

	// lintErrorShown is the error last shown in the echo line for each
	// checker (LintName), so that it is shown once.
	lintErrorShown = map[string]string{}
)

func init() {
	buffer.OnAppend(lintBufferAdded)
	buffer.OnRemove(lintBufferRemoved)

	excommand.RegisterGlobal(&Command{
		CommandName:        "lint",
		CommandDescription: "Check this buffer with the checker of its language mode (php -l, ...)",
		Run: func(ctx context.Context, args []string) (bool, error) {
			ed := activeEditorleaf()
			if ed == nil {
				return true, errors.New("the active window is not an editor")
			}
			eb := ed.EditBuffer()
			p, ok := lintProviderOf(eb)
			if !ok {
				return true, errors.New("the language mode of this buffer has no checker")
			}
			lintRun(eb, func(n int, err error) {
				switch {
				case err != nil:
					gecore.Echo.AddText(fmt.Sprintf("%s: %v", p.LintName(), err)).WithStyle(theme.ColorEchoRed)
				case n == 0:
					gecore.Echo.AddText(fmt.Sprintf("%s: no problems", p.LintName()))
				default:
					gecore.Echo.AddText(fmt.Sprintf("%s: %d problem(s)", p.LintName(), n)).WithStyle(theme.ColorEchoRed)
				}
			})
			return true, nil
		},
	})
}

// lintProviderOf is the checker of the mode of eb, if it has one.
func lintProviderOf(eb *editbuffer.EditBuffer) (lint.Provider, bool) {
	m := eb.GetLangMode()
	if m == nil || *m == nil {
		return nil, false
	}
	p, ok := (*m).(lint.Provider)
	return p, ok
}

// lintBufferAdded: a file was opened. It is checked now, after every save,
// and when its mode or path changes.
func lintBufferAdded(eb *editbuffer.EditBuffer) {
	if _, ok := lintBuffers[eb]; ok {
		return
	}
	again := func() { lintRun(eb, nil) }
	removeSave := eb.AddSaveListener(again)
	removeMode := eb.AddLangModeListener(again)
	removePath := eb.AddPathListener(again)
	lintBuffers[eb] = &lintBuffer{remove: func() {
		removeSave()
		removeMode()
		removePath()
	}}
	lintRun(eb, nil)
}

// lintBufferRemoved: a buffer is being killed.
func lintBufferRemoved(eb *editbuffer.EditBuffer) {
	lb, ok := lintBuffers[eb]
	if !ok {
		return
	}
	lb.remove()
	if lb.cancel != nil {
		lb.cancel()
	}
	delete(lintBuffers, eb)
}

// lintRun checks eb on a goroutine and installs the result on the UI
// goroutine. A run in progress for eb is cancelled. A buffer whose mode has
// no checker loses the lint items it had (its mode changed). done, if not
// nil, is told the number of findings or the error (not called when the
// result is dropped).
func lintRun(eb *editbuffer.EditBuffer, done func(n int, err error)) {
	lb, ok := lintBuffers[eb]
	if !ok {
		return // not a file of ge (or killed)
	}
	if lb.cancel != nil {
		lb.cancel()
		lb.cancel = nil
	}

	p, ok := lintProviderOf(eb)
	path := eb.GetPath()
	if !ok || path == "" {
		diagnostic.SetFrom(eb, lintProducer, nil)
		return
	}

	src, _, err := eb.Bytes()
	if err != nil {
		gelog.Error("lint: buffer text", "path", path, "err", err)
		return
	}
	version := eb.Version()

	lb.gen++
	gen := lb.gen
	ctx, cancel := context.WithTimeout(context.Background(), lintTimeout)
	lb.cancel = cancel

	go func() {
		diags, err := p.Lint(ctx, path, src)
		cancel()
		editorleaf.DispatchUI(func() {
			cur, ok := lintBuffers[eb]
			if !ok || cur.gen != gen {
				return // killed, or checked again since
			}
			cur.cancel = nil
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				lintReportError(p.LintName(), err)
				if done != nil {
					done(0, err)
				}
				return
			}
			delete(lintErrorShown, p.LintName()) // it works (again)
			if eb.Version() != version {
				return // edited meanwhile: the positions are of an older text
			}
			diagnostic.SetFrom(eb, lintProducer, lintItems(diags))
			if done != nil {
				done(len(diags), nil)
			}
		})
	}()
}

// lintItems converts the findings of a checker into diagnostic items.
func lintItems(diags []lint.Diagnostic) []diagnostic.Item {
	items := make([]diagnostic.Item, len(diags))
	for i, d := range diags {
		items[i] = diagnostic.Item{
			Start:    editbuffer.RowsPos{RowIndex: d.StartRow, ColIndex: d.StartCol},
			End:      editbuffer.RowsPos{RowIndex: d.EndRow, ColIndex: d.EndCol},
			Severity: diagnostic.Severity(d.Severity),
			Message:  d.Message,
			Source:   d.Source,
		}
	}
	return items
}

// lintReportError tells in the echo line that a checker could not run, once
// for the same message (a missing php would otherwise be told at every save).
func lintReportError(name string, err error) {
	msg := err.Error()
	if errors.Is(err, lint.ErrNotInstalled) {
		msg = "not installed (or not on PATH)"
	}
	gelog.Error("lint", "checker", name, "err", err)
	if lintErrorShown[name] == msg {
		return
	}
	lintErrorShown[name] = msg
	gecore.Echo.AddText(fmt.Sprintf("Checker %s: %s", name, msg)).WithStyle(theme.ColorEchoRed)
}
