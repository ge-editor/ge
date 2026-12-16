// ge/lsp_status.go
//
// ESC x lsp-status   how the buffer is served by a language server
// ESC x lsp-restart  start the language server of the buffer again

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/language/lsp"
)

func init() {
	excommand.RegisterGlobal(&Command{
		CommandName:        "lsp-status",
		CommandDescription: "Show how the language server serves this buffer (server, root, state, last error)",
		Run: func(ctx context.Context, args []string) (bool, error) {
			ed := activeEditorleaf()
			if ed == nil {
				return true, errors.New("the active window is not an editor")
			}
			gecore.Echo.AddText(lspStatus(ed.EditBuffer()))
			return true, nil
		},
	})
	excommand.RegisterGlobal(&Command{
		CommandName:        "lsp-restart",
		CommandDescription: "Stop the language server of this buffer and start it again for the buffers it served",
		Run: func(ctx context.Context, args []string) (bool, error) {
			ed := activeEditorleaf()
			if ed == nil {
				return true, errors.New("the active window is not an editor")
			}
			return true, lspRestart(ed.EditBuffer())
		},
	})
}

// lspTarget is how a buffer would be served: the server of its mode and the
// Manager (workspace, root) it belongs to.
type lspTarget struct {
	path string
	mode string
	cfg  lsp.ServerConfig
	ws   string // workspace name
	key  string // the key of lspManagers
	root string
}

// lspTargetOf works out lspTarget for eb, or why it has no language server.
func lspTargetOf(eb *editbuffer.EditBuffer) (lspTarget, error) {
	var t lspTarget
	m := eb.GetLangMode()
	if m == nil || *m == nil {
		return t, errors.New("the buffer has no language mode")
	}
	t.mode = (*m).Name()
	provider, ok := (*m).(lsp.LanguageServerProvider)
	if !ok {
		return t, fmt.Errorf("the language mode %s has no language server", t.mode)
	}
	t.cfg = provider.LSPServer()

	t.path = eb.GetPath()
	if t.path == "" {
		return t, errors.New("the buffer is not a file")
	}
	if abs, err := filepath.Abs(t.path); err == nil {
		t.path = abs
	}

	ws := lspWorkspaceOf(eb)
	if ws == nil {
		return t, errors.New("there is no workspace yet")
	}
	t.ws = ws.Name
	t.root = lspRootFor(ws, t.path)
	t.key = ws.ID + "\x00" + t.root
	return t, nil
}

// lspStatus is one line about how eb is served:
//
//	gopls: running | root ~/go/ge-dev | workspace default | Go | synced
func lspStatus(eb *editbuffer.EditBuffer) string {
	t, err := lspTargetOf(eb)
	if err != nil {
		return "No language server: " + err.Error()
	}

	state := "not started"
	if m, ok := lspManagers[t.key]; ok {
		state = m.ServerState(t.cfg)
	}
	synced := "not synced"
	if _, _, ok := lspFindManager(eb); ok {
		synced = "synced"
	}

	parts := []string{
		t.cfg.Command + ": " + state,
		"root " + displayDir(t.root, userHome()),
		"workspace " + t.ws,
		t.mode,
		synced,
	}
	if msg := lspErrors[t.cfg.Command]; msg != "" {
		parts = append(parts, "last error: "+msg)
	}
	return strings.Join(parts, " | ")
}

// lspRestart stops the Manager that serves eb (its servers, for every buffer
// of the same workspace and root) and attaches those buffers again, which
// starts a new server. It also brings back a server whose initialize failed,
// which the Manager does not start again by itself.
func lspRestart(eb *editbuffer.EditBuffer) error {
	t, err := lspTargetOf(eb)
	if err != nil {
		return errors.New("No language server: " + err.Error())
	}

	if m, ok := lspManagers[t.key]; ok {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := m.Shutdown(ctx)
		cancel()
		if err != nil {
			lspReportError(t.cfg.Command, fmt.Errorf("shutdown: %w", err))
		}
		delete(lspManagers, t.key)
		lspDropFileDiagnostics(t.key)
	}

	// A new error of the new server is told again.
	delete(lspErrors, t.cfg.Command)
	delete(lspErrorShown, t.cfg.Command)

	// Every buffer that belongs to the same Manager, eb too.
	n := 0
	for b := range lspBuffers {
		bt, err := lspTargetOf(b)
		if err != nil || bt.key != t.key {
			continue
		}
		lspReattach(b)
		n++
	}
	gecore.Echo.AddText(fmt.Sprintf("Restarted %s for %d buffers (root %s)", t.cfg.Command, n, displayDir(t.root, userHome())))
	return nil
}
