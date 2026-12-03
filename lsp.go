// ge/lsp.go
//
// Connects the editor to the language servers.
//
// Dependency directions (language depends on gecore and editorleaf, never
// the reverse) leave this package, which sees everything, as the only place
// that can join them:
//
//	editorleaf/buffer   announces: a buffer was added / is being removed
//	editorleaf/editbuffer  announces: changes (with versions) and saves
//	editorleaf/diagnostic  shows diagnostics through the panes' highlight layers
//	language/lsp        Manager: servers + one sync session per buffer
//	language/mode       a Mode may implement lsp.LanguageServerProvider
//
// Ownership: a language server belongs to a Workspace, not to a Leaf. One
// Manager exists per (workspace, root), where root is the project root of the
// file (see lspRootFor): normally the directory with go.mod or .git, bounded
// by the directories of the workspace. A workspace that has no directory (the
// default when ge is started on a file) still serves its files, each from its
// own project root. The same language in two workspaces gets two server
// processes, as designed.
//
// Everything here runs on the UI goroutine.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
	"github.com/ge-editor/editorleaf/diagnostic"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/language/lsp"
	"github.com/ge-editor/language/lsp/ebadapter"
	"github.com/ge-editor/utils"
)

var (
	// lspManagers: key is workspace ID + "\x00" + directory.
	lspManagers = map[string]*lsp.Manager{}

	// lspServers maps a languageId to how its server starts. It is filled
	// from the modes of the buffers seen so far (see lspOpen) and read by
	// the Managers' Servers callback.
	lspServers = map[string]lsp.ServerConfig{}
)

func init() {
	buffer.OnAppend(lspBufferAdded)
	buffer.OnRemove(lspBufferRemoved)
	workspace.OnClose(lspWorkspaceClosed)
	editorleaf.SetLanguageService(lspService{})
	editorleaf.SetCompletionPicker(lspCompletionPicker)
	editorleaf.SetLocationPicker(lspLocationPicker)
	editorleaf.SetPreviewPicker(lspPreviewPicker)
	editorleaf.SetListPicker(lspListPicker)
}

// lspBufferAdded: a buffer was added to BufferSets (a file was opened).
// Before the first workspace exists there is nothing to attach to; those
// buffers are picked up by lspAttachExistingBuffers.
func lspBufferAdded(eb *editbuffer.EditBuffer) {
	ws := workspace.Current()
	if ws == nil {
		gelog.Debug("lsp: no workspace yet; the buffer is attached later", "path", eb.GetPath())
		return
	}
	lspOpen(ws, eb)
}

// lspBufferRemoved: a buffer is being killed.
func lspBufferRemoved(eb *editbuffer.EditBuffer) {
	b := ebadapter.New(eb)
	for _, m := range lspManagers {
		m.Close(b) // a no-op for a manager that does not have the buffer
	}
}

// lspAttachExistingBuffers opens the buffers that were created before the
// workspaces were set up (the files of the command line).
func lspAttachExistingBuffers() {
	ws := workspace.Current()
	if ws == nil || editorleaf.BufferSets == nil {
		return
	}
	for _, bs := range *editorleaf.BufferSets {
		lspOpen(ws, bs.EditBuffer)
	}
}

// lspWorkspaceClosed stops the language servers of a closing workspace.
func lspWorkspaceClosed(ws *workspace.Workspace) {
	prefix := ws.ID + "\x00"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for key, m := range lspManagers {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		if err := m.Shutdown(ctx); err != nil {
			gelog.Error("lsp: shutdown", "workspace", ws.Name, "err", err)
		}
		delete(lspManagers, key)
	}
}

// lspShutdownAll stops every language server; called before quitting.
func lspShutdownAll() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for key, m := range lspManagers {
		if err := m.Shutdown(ctx); err != nil {
			gelog.Error("lsp: shutdown", "err", err)
		}
		delete(lspManagers, key)
	}
}

// lspOpen starts synchronizing eb with the language server of its mode, if
// the mode has one and the file belongs to a directory of ws.
func lspOpen(ws *workspace.Workspace, eb *editbuffer.EditBuffer) {
	m := eb.GetLangMode()
	if m == nil || *m == nil {
		return
	}
	provider, ok := (*m).(lsp.LanguageServerProvider)
	if !ok {
		return
	}

	path := eb.GetPath()
	if path == "" {
		return // no file: minibuffer and the like
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	dir := lspRootFor(ws, path)

	id := provider.LSPLanguageID()
	lspServers[id] = provider.LSPServer()
	gelog.Debug("lsp: open", "path", path, "root", dir, "server", lspServers[id].Command)

	mgr, err := lspManagerFor(ws, dir)
	if err != nil {
		gelog.Error("lsp: manager", "dir", dir, "err", err)
		return
	}
	if err := mgr.Open(ebadapter.New(eb), id); err != nil && !errors.Is(err, lsp.ErrNoServer) {
		// Typically: the server binary is not installed. Not worth
		// interrupting the user; it is in the log.
		gelog.Error("lsp: open", "path", path, "err", err)
	}
}

// lspProjectMarkers mark the root of a project: a language server such as
// gopls expects to be started in a directory that has one. tsconfig.json,
// jsconfig.json and package.json are the markers of a JavaScript project.
var lspProjectMarkers = []string{"go.work", "go.mod", "tsconfig.json", "jsconfig.json", "package.json", ".git"}

// lspRootFor returns the directory in which the language server for path is
// started. It never fails: a file always has some directory.
//
//  1. The project root nearest to the file, found by walking up from the
//     file's directory until a directory has a project marker. The walk
//     stops at the deepest directory of ws that contains the file (so a
//     marker above the workspace's own directory is not taken), and when the
//     workspace has no such directory it goes as far as the home directory
//     (which is never the root: an editor started on a file in ~ must not
//     make the server index the whole home).
//  2. Otherwise the directory of ws that contains the file.
//  3. Otherwise the directory of the file itself.
//
// 3 is what makes "ge file.go" work: a workspace without directories (the
// default when none is given on the command line) has nothing to contain
// the file.
func lspRootFor(ws *workspace.Workspace, path string) string {
	fileDir := filepath.Dir(path)

	wsDir := ""
	for _, d := range ws.Directories {
		abs, err := filepath.Abs(d)
		if err != nil {
			continue
		}
		// Inside the directory; case is ignored when its file system ignores it.
		if !utils.IsWithinDir(path, abs) {
			continue
		}
		if len(abs) > len(wsDir) {
			wsDir = abs
		}
	}

	if root := lspProjectRoot(fileDir, wsDir); root != "" {
		return root
	}
	if wsDir != "" {
		return wsDir
	}
	return fileDir
}

// lspProjectRoot walks up from start (inclusive) to limit (inclusive; no limit
// if "") and returns the first directory that has a project marker, or "".
// It does not go to the home directory or above, unless limit is the home
// directory itself.
func lspProjectRoot(start, limit string) string {
	home, _ := os.UserHomeDir()

	for dir := start; ; {
		if home != "" && dir == home && dir != limit {
			return ""
		}
		for _, marker := range lspProjectMarkers {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
		}
		if dir == limit {
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func lspManagerFor(ws *workspace.Workspace, dir string) (*lsp.Manager, error) {
	key := ws.ID + "\x00" + dir
	if m, ok := lspManagers[key]; ok {
		return m, nil
	}

	m, err := lsp.NewManager(lsp.ManagerOptions{
		RootPath: dir,
		Servers: func(languageID string) (lsp.ServerConfig, bool) {
			cfg, ok := lspServers[languageID]
			return cfg, ok
		},
		Dispatch:      editorleaf.DispatchUI,
		OnDiagnostics: lspOnDiagnostics,
		Logf: func(format string, args ...any) {
			gelog.Debug(fmt.Sprintf(format, args...))
		},
	})
	if err != nil {
		return nil, err
	}
	lspManagers[key] = m
	return m, nil
}

// lspOnDiagnostics receives the diagnostics of a buffer from a language
// server (UI goroutine) and hands them to the highlight layers.
//
// The positions refer to the buffer text of u.Version. If the user has typed
// since, the update is stale: it is dropped, and the server, which analyzes
// again after every change, publishes a fresh one for the new text.
func lspOnDiagnostics(buf lsp.Buffer, u lsp.DiagnosticsUpdate) {
	ab, ok := buf.(*ebadapter.Buffer)
	if !ok {
		return
	}
	eb := ab.EB
	if eb.Version() != u.Version {
		return
	}

	items := make([]diagnostic.Item, len(u.Items))
	for i, d := range u.Items {
		items[i] = diagnostic.Item{
			Start:    editbuffer.RowsPos{RowIndex: d.Start.Row, ColIndex: d.Start.Col},
			End:      editbuffer.RowsPos{RowIndex: d.End.Row, ColIndex: d.End.Col},
			Severity: diagnostic.Severity(d.Severity),
			Message:  d.Message,
			Source:   d.Source,
			Code:     d.Code,
		}
	}
	diagnostic.Set(eb, items)
}

// ---- hover and definition ----

var errNoLanguageServer = errors.New("No language server for this buffer")

// lspService implements editorleaf.LanguageService with the Managers.
type lspService struct{}

// managerOf finds the Manager that synchronizes eb.
func (lspService) managerOf(eb *editbuffer.EditBuffer) (*lsp.Manager, lsp.Buffer, bool) {
	b := ebadapter.New(eb)
	for _, m := range lspManagers {
		if m.Opened(b) {
			return m, b, true
		}
	}
	return nil, nil, false
}

// HasLanguageServer implements editorleaf.LanguageServerChecker: whether a
// language server has eb open (what the requests need, see managerOf).
func (s lspService) HasLanguageServer(eb *editbuffer.EditBuffer) bool {
	_, _, ok := s.managerOf(eb)
	return ok
}

func (s lspService) Hover(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, done func(string, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done("", errNoLanguageServer)
		return
	}
	m.Hover(b, lsp.Pos{Row: pos.RowIndex, Col: pos.ColIndex}, done)
}

func (s lspService) Definition(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, done func([]editorleaf.Location, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.Definition(b, lsp.Pos{Row: pos.RowIndex, Col: pos.ColIndex}, func(locs []lsp.Location, err error) {
		done(toEditorleafLocations(locs), err)
	})
}

func (s lspService) Complete(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, done func([]editorleaf.CompletionItem, error)) {
	s.CompleteTriggered(eb, pos, "", done)
}

// CompleteTriggered implements editorleaf.CompletionTriggerer.
func (s lspService) CompleteTriggered(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, trigger string, done func([]editorleaf.CompletionItem, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.CompletionTriggered(b, lsp.Pos{Row: pos.RowIndex, Col: pos.ColIndex}, trigger, func(items []lsp.CompletionItem, err error) {
		out := make([]editorleaf.CompletionItem, len(items))
		for i, it := range items {
			out[i] = editorleaf.CompletionItem{
				Label:         it.Label,
				Kind:          it.Kind,
				Detail:        it.Detail,
				Filter:        it.FilterText,
				Edit:          toEditorleafEdit(it.Edit),
				Documentation: it.Documentation,
			}
			for _, a := range it.Additional {
				out[i].Additional = append(out[i].Additional, toEditorleafEdit(a))
			}
			if it.Resolvable {
				it := it
				out[i].Resolve = func(done func(string, error)) {
					m.ResolveCompletion(b, it, done)
				}
			}
		}
		done(out, err)
	})
}

// CompletionTriggerCharacters implements editorleaf.CompletionTriggerer.
func (s lspService) CompletionTriggerCharacters(eb *editbuffer.EditBuffer) []string {
	m, b, ok := s.managerOf(eb)
	if !ok {
		return nil
	}
	return m.CompletionTriggerCharacters(b)
}

func toEditorleafEdit(e lsp.TextEdit) editorleaf.TextEdit {
	return editorleaf.TextEdit{
		Start:   editbuffer.RowsPos{RowIndex: e.Start.Row, ColIndex: e.Start.Col},
		End:     editbuffer.RowsPos{RowIndex: e.End.Row, ColIndex: e.End.Col},
		NewText: e.NewText,
	}
}

func (s lspService) References(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, done func([]editorleaf.Location, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.References(b, lsp.Pos{Row: pos.RowIndex, Col: pos.ColIndex}, func(locs []lsp.Location, err error) {
		done(toEditorleafLocations(locs), err)
	})
}

func toEditorleafLocations(locs []lsp.Location) []editorleaf.Location {
	out := make([]editorleaf.Location, len(locs))
	for i, l := range locs {
		out[i] = editorleaf.Location{
			Path: l.Path,
			Pos:  editbuffer.RowsPos{RowIndex: l.Start.Row, ColIndex: l.Start.Col},
			Text: l.Text,
		}
	}
	return out
}

func (s lspService) Rename(eb *editbuffer.EditBuffer, pos editbuffer.RowsPos, newName string, done func(*editorleaf.WorkspaceEdit, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.Rename(b, lsp.Pos{Row: pos.RowIndex, Col: pos.ColIndex}, newName, func(we *lsp.WorkspaceEdit, err error) {
		if err != nil {
			done(nil, err)
			return
		}

		done(toEditorleafWorkspaceEdit(we), nil)
	})
}

func (s lspService) DocumentSymbols(eb *editbuffer.EditBuffer, done func([]editorleaf.Symbol, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.DocumentSymbols(b, func(symbols []lsp.Symbol, err error) {
		done(toEditorleafSymbols(symbols), err)
	})
}

func (s lspService) WorkspaceSymbols(eb *editbuffer.EditBuffer, query string, done func([]editorleaf.Symbol, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, errNoLanguageServer)
		return
	}
	m.WorkspaceSymbols(b, query, func(symbols []lsp.Symbol, err error) {
		done(toEditorleafSymbols(symbols), err)
	})
}

func toEditorleafSymbols(symbols []lsp.Symbol) []editorleaf.Symbol {
	out := make([]editorleaf.Symbol, len(symbols))
	for i, s := range symbols {
		out[i] = editorleaf.Symbol{
			Name:      s.Name,
			Kind:      s.Kind,
			Container: s.Container,
			Depth:     s.Depth,
			Location: editorleaf.Location{
				Path: s.Location.Path,
				Pos:  editbuffer.RowsPos{RowIndex: s.Location.Start.Row, ColIndex: s.Location.Start.Col},
				Text: s.Location.Text,
			},
		}
	}
	return out
}

func (s lspService) Format(eb *editbuffer.EditBuffer, done func(editorleaf.FormatResult, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(editorleaf.FormatResult{}, errNoLanguageServer)
		return
	}

	// The user's own settings for the language: many servers ignore them
	// (gopls formats as gofmt does), others follow them.
	opts := lsp.FormatOptions{TabSize: 4}
	if mode := eb.GetLangMode(); mode != nil && *mode != nil {
		opts.TabSize = (*mode).GetTabWidth()
		opts.InsertSpaces = (*mode).GetSoftTab()
	}

	m.Format(b, opts, func(res lsp.FormatResult, err error) {
		out := editorleaf.FormatResult{Version: res.Version}
		for _, e := range res.Edits {
			out.Edits = append(out.Edits, toEditorleafEdit(e))
		}
		done(out, err)
	})
}

func (s lspService) CodeActions(eb *editbuffer.EditBuffer, start, end editbuffer.RowsPos, done func([]editorleaf.CodeAction, int, error)) {
	m, b, ok := s.managerOf(eb)
	if !ok {
		done(nil, 0, errNoLanguageServer)
		return
	}
	m.CodeActions(b,
		lsp.Pos{Row: start.RowIndex, Col: start.ColIndex},
		lsp.Pos{Row: end.RowIndex, Col: end.ColIndex},
		func(res lsp.CodeActionsResult, err error) {
			if err != nil {
				done(nil, 0, err)
				return
			}
			out := make([]editorleaf.CodeAction, len(res.Actions))
			for i, a := range res.Actions {
				out[i] = editorleaf.CodeAction{
					Title:     a.Title,
					Kind:      a.Kind,
					Preferred: a.Preferred,
					Edit:      toEditorleafWorkspaceEdit(a.Edit),
				}
			}
			done(out, res.Skipped, nil)
		})
}

func toEditorleafWorkspaceEdit(we *lsp.WorkspaceEdit) *editorleaf.WorkspaceEdit {
	out := &editorleaf.WorkspaceEdit{Files: make([]editorleaf.FileEdit, len(we.Files))}
	for i, f := range we.Files {
		fe := editorleaf.FileEdit{Path: f.Path, Open: f.Open, Version: f.Version}
		for _, e := range f.Edits {
			fe.Edits = append(fe.Edits, toEditorleafEdit(e))
		}
		out.Files[i] = fe
	}
	return out
}
