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
	"sync"
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
	"github.com/ge-editor/editorleaf/diagnostic"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/language/lsp"
	"github.com/ge-editor/language/lsp/ebadapter"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

var (
	// lspManagers: key is workspace ID + "\x00" + directory.
	lspManagers = map[string]*lsp.Manager{}

	// lspServers maps a languageId to how its server starts. It is filled
	// from the modes of the buffers seen so far (see lspOpen) and read by
	// the Managers' Servers callback.
	lspServers = map[string]lsp.ServerConfig{}

	// lspBuffers are the buffers that are files of ge (added to BufferSets
	// and not removed yet), with what lspOpen needs to attach them again.
	lspBuffers = map[*editbuffer.EditBuffer]*lspBuffer{}

	// lspErrors is the last error of each server command (the Command of its
	// ServerConfig), for ESC x lsp-status; lspErrorShown is the message last
	// shown in the echo line for it, so that it is shown once.
	lspErrors     = map[string]string{}
	lspErrorShown = map[string]string{}
)

// lspBuffer is what is kept of a buffer for the language servers.
type lspBuffer struct {
	// wsID is the workspace the buffer was attached in ("": none yet). It
	// is attached in the same one again (lspReattach) while it is open.
	wsID string
	// remove takes the listeners off the buffer.
	remove func()
}

// lspLogf receives the stderr of the language servers and the messages of
// the LSP manager. It is set only in a debug build (lsp_log_debug.go); nil
// discards them, so a release build does not format every line.
var lspLogf func(format string, args ...any)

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
//
// A change of the language mode (ESC x language ...) or of the path (Save
// as) attaches the buffer again: to the server of its new mode, or under its
// new name.
func lspBufferAdded(eb *editbuffer.EditBuffer) {
	if _, ok := lspBuffers[eb]; !ok {
		removeMode := eb.AddLangModeListener(func() { lspReattach(eb) })
		removePath := eb.AddPathListener(func() { lspReattach(eb) })
		lspBuffers[eb] = &lspBuffer{remove: func() {
			removeMode()
			removePath()
		}}
	}

	ws := workspace.Current()
	if ws == nil {
		gelog.Debug("lsp: no workspace yet; the buffer is attached later", "path", eb.GetPath())
		return
	}
	lspOpen(ws, eb)
}

// lspBufferRemoved: a buffer is being killed.
func lspBufferRemoved(eb *editbuffer.EditBuffer) {
	if lb, ok := lspBuffers[eb]; ok {
		lb.remove()
		delete(lspBuffers, eb)
	}
	lspDetach(eb)
}

// lspDetach stops synchronizing eb with any language server.
func lspDetach(eb *editbuffer.EditBuffer) {
	b := ebadapter.New(eb)
	for _, m := range lspManagers {
		m.Close(b) // a no-op for a manager that does not have the buffer
	}
}

// lspWorkspaceOf is the workspace eb is attached in, or the current one when
// it was not attached yet or that workspace was closed.
func lspWorkspaceOf(eb *editbuffer.EditBuffer) *workspace.Workspace {
	if lb, ok := lspBuffers[eb]; ok && lb.wsID != "" {
		if ws := workspace.FindByID(lb.wsID); ws != nil {
			return ws
		}
	}
	return workspace.Current()
}

// lspReattach attaches eb again: to the server of its mode as it is now,
// under its path as it is now, in its workspace (see lspWorkspaceOf). It is
// also what brings a buffer back after its server exited or its workspace
// was closed.
func lspReattach(eb *editbuffer.EditBuffer) {
	if _, ok := lspBuffers[eb]; !ok {
		return // not a file of ge (or killed)
	}
	lspDetach(eb)
	if ws := lspWorkspaceOf(eb); ws != nil {
		lspOpen(ws, eb)
	}
}

// lspReportError records the error of a server for ESC x lsp-status, and
// tells it in the echo line, once for the same message.
func lspReportError(command string, err error) {
	msg := err.Error()
	lspErrors[command] = msg
	gelog.Error("lsp", "server", command, "err", msg)
	if lspErrorShown[command] == msg {
		return
	}
	lspErrorShown[command] = msg
	gecore.Echo.AddText(fmt.Sprintf("Language server %s: %s (ESC x lsp-status)", command, msg)).
		WithStyle(theme.ColorEchoRed)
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
// The Managers are closed here; waiting for the servers to exit is done on
// another goroutine, so that a slow server does not hold the UI.
func lspWorkspaceClosed(ws *workspace.Workspace) {
	prefix := ws.ID + "\x00"

	var waits []func(context.Context) error
	for key, m := range lspManagers {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		waits = append(waits, m.StartShutdown())
		delete(lspManagers, key)
		lspDropFileDiagnostics(key)
	}
	if len(waits) == 0 {
		return
	}
	name := ws.Name
	lspStopping.Add(1)
	go func() {
		defer lspStopping.Done()
		lspWaitShutdown(waits, "workspace", name)
	}()
}

// lspStopping counts the workspaces whose servers are still being waited for
// (lspWorkspaceClosed): quitting waits for them too (lspShutdownAll), so that
// no server is left running.
var lspStopping sync.WaitGroup

// lspShutdownAll stops every language server; called before quitting. The
// servers are waited for together, for 5 seconds in all.
func lspShutdownAll() {
	var waits []func(context.Context) error
	for key, m := range lspManagers {
		waits = append(waits, m.StartShutdown())
		delete(lspManagers, key)
		lspDropFileDiagnostics(key)
	}
	lspWaitShutdown(waits)
	lspStopping.Wait() // each waits 5 seconds at most
}

// lspWaitShutdown waits for the Managers that waits are of (StartShutdown),
// together, for 5 seconds in all, and logs their errors with logArgs.
func lspWaitShutdown(waits []func(context.Context) error, logArgs ...any) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	for _, wait := range waits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := wait(ctx); err != nil {
				gelog.Error("lsp: shutdown", append(logArgs[:len(logArgs):len(logArgs)], "err", err)...)
			}
		}()
	}
	wg.Wait()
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
	if lb, ok := lspBuffers[eb]; ok {
		lb.wsID = ws.ID
	}

	id := provider.LSPLanguageID()
	cfg := provider.LSPServer()
	lspServers[id] = cfg
	gelog.Debug("lsp: open", "path", path, "root", dir, "server", cfg.Command)

	mgr, err := lspManagerFor(ws, dir)
	if err != nil {
		gelog.Error("lsp: manager", "dir", dir, "err", err)
		return
	}
	if err := mgr.Open(ebadapter.New(eb), id); err != nil && !errors.Is(err, lsp.ErrNoServer) {
		// Typically: the server binary is not installed, or its
		// initialize failed. Told once in the echo line.
		lspReportError(cfg.Command, err)
	}
}

// lspProjectMarkers mark the root of a project: a language server such as
// gopls expects to be started in a directory that has one. tsconfig.json,
// jsconfig.json and package.json are the markers of a JavaScript project;
// compile_commands.json, compile_flags.txt and .clangd those of a C or C++
// project (clangd itself also looks for compile_commands.json in a build/
// directory under the root); composer.json and the settings of Phpactor
// those of a PHP project.
var lspProjectMarkers = []string{
	"go.work", "go.mod",
	"tsconfig.json", "jsconfig.json", "package.json",
	"compile_commands.json", "compile_flags.txt", ".clangd",
	"composer.json", ".phpactor.json", ".phpactor.yml",
	".git",
}

// lspWorkspaceMarker joins several projects into one: a go.work above the
// nearest project root wins over it (see lspProjectRoot).
const lspWorkspaceMarker = "go.work"

// lspRootFor returns the directory in which the language server for path is
// started. It never fails: a file always has some directory.
//
//  1. The project root nearest to the file, found by walking up from the
//     file's directory until a directory has a project marker; but a
//     directory with a go.work above it (within the same bounds) is taken
//     instead, so that the modules of a Go workspace share one server and
//     references and rename reach across them. The walk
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
// When a directory above that one (within the same bounds) has a go.work,
// that directory is returned instead: the modules of a Go workspace
// (go.work) are one project for gopls.
// It does not go to the home directory or above, unless limit is the home
// directory itself.
func lspProjectRoot(start, limit string) string {
	root := lspFindUp(start, limit, lspProjectMarkers)
	if root == "" || lspHasMarker(root, lspWorkspaceMarker) {
		return root
	}
	if parent := filepath.Dir(root); parent != root && root != limit {
		if w := lspFindUp(parent, limit, []string{lspWorkspaceMarker}); w != "" {
			return w
		}
	}
	return root
}

// lspHasMarker reports whether dir has the file marker.
func lspHasMarker(dir, marker string) bool {
	_, err := os.Stat(filepath.Join(dir, marker))
	return err == nil
}

// lspFindUp walks up from start (inclusive) to limit (inclusive; no limit if
// "") and returns the first directory that has one of markers, or "". It
// does not go to the home directory or above, unless limit is the home
// directory itself.
func lspFindUp(start, limit string, markers []string) string {
	home, _ := os.UserHomeDir()

	for dir := start; ; {
		if home != "" && dir == home && dir != limit {
			return ""
		}
		for _, marker := range markers {
			if lspHasMarker(dir, marker) {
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

	var m *lsp.Manager
	m, err := lsp.NewManager(lsp.ManagerOptions{
		RootPath: dir,
		Servers: func(languageID string) (lsp.ServerConfig, bool) {
			cfg, ok := lspServers[languageID]
			return cfg, ok
		},
		Dispatch:      editorleaf.DispatchUI,
		OnDiagnostics: lspOnDiagnostics,
		OnFileDiagnostics: func(path string, items []lsp.FileDiagnostic) {
			// Late calls of a Manager that was shut down (and maybe
			// replaced under the same key) are ignored.
			if lspManagers[key] == m {
				lspSetFileDiagnostics(key, path, items)
			}
		},
		OnServerError: lspReportError,
		Logf:          lspLogf,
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

// managerOf finds the Manager that synchronizes eb. A buffer that has none
// (its server exited, its workspace was closed, it was not attached) is
// attached again first: a server that went away is started again by the
// next request.
func (lspService) managerOf(eb *editbuffer.EditBuffer) (*lsp.Manager, lsp.Buffer, bool) {
	if m, b, ok := lspFindManager(eb); ok {
		return m, b, true
	}
	lspReattach(eb)
	return lspFindManager(eb)
}

// lspFindManager finds the Manager that has eb open.
func lspFindManager(eb *editbuffer.EditBuffer) (*lsp.Manager, lsp.Buffer, bool) {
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
	// Asked for every typed character: no attaching again here (managerOf
	// does that for the requests the user makes).
	m, b, ok := lspFindManager(eb)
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
