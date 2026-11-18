package main

import (
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/remote"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
)

// Server side of ge-remote. Requests arrive on connection goroutines
// (gecore/remote.Server); they are queued here and executed on the main
// loop, where the editor state may be touched: submitRemote posts an
// EventInterrupt, event() calls handleRemoteJobs with uiMu held, and a
// redraw follows as after any event. The response is sent once the
// operation has finished.

const (
	remoteMarker = "ge-remote"
	// remoteWait is shorter than the CLI's own timeout, so that the CLI
	// normally receives ExitTimeout from ge rather than giving up itself.
	remoteWait = 8 * time.Second
)

type remoteJob struct {
	req       remote.Request
	done      chan remote.Response // buffered: the main loop never blocks
	abandoned atomic.Bool          // the requester timed out; do not run it
}

var (
	remoteJobs       = make(chan *remoteJob, 16)
	remoteScratchSeq int // only touched on the main loop
)

func startRemoteServer() *remote.Server {
	srv, err := remote.Listen(os.Getpid(), remote.HandlerFunc(submitRemote))
	if err != nil {
		gelog.Error("remote: " + err.Error())
		return nil
	}
	return srv
}

func remoteFail(code remote.ExitCode, format string, args ...any) remote.Response {
	return remote.Response{Code: code, Error: fmt.Sprintf(format, args...)}
}

// submitRemote runs on a connection goroutine.
func submitRemote(req remote.Request) remote.Response {
	job := &remoteJob{req: req, done: make(chan remote.Response, 1)}
	select {
	case remoteJobs <- job:
	default:
		return remoteFail(remote.ExitOperationFailed, "ge is busy")
	}
	if !postRemoteEvent() {
		job.abandoned.Store(true)
		return remoteFail(remote.ExitOperationFailed, "ge is not accepting requests")
	}
	select {
	case resp := <-job.done:
		return resp
	case <-time.After(remoteWait):
		job.abandoned.Store(true)
		return remoteFail(remote.ExitTimeout, "ge did not finish in time")
	}
}

func postRemoteEvent() (ok bool) {
	// EventQ is closed by Fini: a request while ge quits must not panic.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	select {
	case screen.Get().EventQ() <- tcell.NewEventInterrupt(remoteMarker):
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

// handleRemoteJobs runs on the main loop (event holds uiMu).
func handleRemoteJobs() {
	for {
		select {
		case job := <-remoteJobs:
			if job.abandoned.Load() {
				continue
			}
			job.done <- safeExecRemote(job.req)
		default:
			return
		}
	}
}

func safeExecRemote(req remote.Request) (resp remote.Response) {
	defer func() {
		if r := recover(); r != nil {
			gelog.Error(fmt.Sprintf("remote: panic: %v", r))
			resp = remoteFail(remote.ExitOperationFailed, "internal error: %v", r)
		}
	}()
	return execRemote(req)
}

func execRemote(req remote.Request) remote.Response {
	switch req.Op {
	case remote.OpList:
		return remoteList()
	case remote.OpGetBuffer:
		return remoteGetBuffer(req)
	case remote.OpOpen, remote.OpSwitch, remote.OpNewBuffer, remote.OpReplaceBuffer, remote.OpInsert:
		// A menu or prompt owns the keyboard; editing under it would
		// confuse both. (Reading is fine.)
		if modeManager.IsInMode() {
			return remoteFail(remote.ExitOperationFailed, "ge is busy: a menu or prompt is open")
		}
	default:
		return remoteFail(remote.ExitUnsupportedOperation, "unsupported operation %q", req.Op)
	}

	switch req.Op {
	case remote.OpOpen, remote.OpSwitch:
		return remoteOpen(req)
	case remote.OpNewBuffer:
		return remoteNewBuffer(req)
	default: // replace-buffer, insert
		return remoteEdit(req)
	}
}

// ----------------------------------------------------------------------
// Target resolution
// ----------------------------------------------------------------------

type remoteTarget struct {
	w  *workspace.Workspace
	rt *tree.RootTreeStruct
}

// resolveRemoteTarget finds the workspace and RootTree a request addresses.
// Empty names mean the current ones. With create, a missing workspace or
// RootTree is made (never one that merely has the same name in another
// instance); without it a missing one is an error. A workspace other than
// the displayed one is addressed through its first RootTree.
func resolveRemoteTarget(req remote.Request, create bool) (remoteTarget, *remote.Response) {
	fail := func(code remote.ExitCode, format string, args ...any) (remoteTarget, *remote.Response) {
		r := remoteFail(code, format, args...)
		return remoteTarget{}, &r
	}

	w := workspace.Current()
	createdWorkspace := false
	if req.Work != "" {
		w = workspace.Find(req.Work)
		if w == nil {
			if !create {
				return fail(remote.ExitWorkspaceNotFound, "workspace %q not found", req.Work)
			}
			if err := workspace.ValidateName("workspace", req.Work); err != nil {
				return fail(remote.ExitInvalidArgument, "%v", err)
			}
			dir := req.Cwd
			if dir == "" {
				dir, _ = os.Getwd()
			}
			nw, err := workspace.New(req.Work, []string{dir})
			if err != nil {
				return fail(remote.ExitOperationFailed, "%v", err)
			}
			w, createdWorkspace = nw, true
		}
	}
	if w == nil {
		return fail(remote.ExitWorkspaceNotFound, "no current workspace")
	}
	rollback := func() {
		if createdWorkspace {
			_ = w.Close()
		}
	}
	newRootTree := func(name string) (*tree.RootTreeStruct, *remote.Response) {
		if err := workspace.ValidateName("RootTree", name); err != nil {
			rollback()
			r := remoteFail(remote.ExitInvalidArgument, "%v", err)
			return nil, &r
		}
		rt, err := w.NewRootTree(name, tree.LeafTypes.GetDefaultLeafType())
		if err != nil {
			rollback()
			r := remoteFail(remote.ExitOperationFailed, "%v", err)
			return nil, &r
		}
		return rt, nil
	}

	var rt *tree.RootTreeStruct
	switch {
	case req.RootTree != "":
		for _, c := range w.RootTrees {
			if c.Name == req.RootTree {
				rt = c
				break
			}
		}
		if rt == nil {
			if !create {
				return fail(remote.ExitRootTreeNotFound, "RootTree %q not found in workspace %q", req.RootTree, w.Name)
			}
			var errResp *remote.Response
			if rt, errResp = newRootTree(req.RootTree); errResp != nil {
				return remoteTarget{}, errResp
			}
		}
	case w == workspace.Current():
		rt = tree.CurrentRootTree()
	case len(w.RootTrees) > 0:
		rt = w.RootTrees[0]
	default: // a workspace that was just created
		var errResp *remote.Response
		if rt, errResp = newRootTree("main"); errResp != nil {
			return remoteTarget{}, errResp
		}
	}
	if rt == nil {
		return fail(remote.ExitRootTreeNotFound, "no RootTree")
	}
	return remoteTarget{w: w, rt: rt}, nil
}

// showRemoteTarget displays the target RootTree.
func showRemoteTarget(t remoteTarget) *remote.Response {
	if t.rt == tree.CurrentRootTree() {
		return nil
	}
	if err := workspace.Switch(workspace.Entry{Workspace: t.w, RootTree: t.rt}); err != nil {
		r := remoteFail(remote.ExitOperationFailed, "%v", err)
		return &r
	}
	return nil
}

// remoteEditor returns the editor of the active leaf of rt. Another kind of
// leaf (the explorer, for one) has no buffer.
func remoteEditor(rt *tree.RootTreeStruct) (*editorleaf.Editorleaf, *remote.Response) {
	at := rt.Active
	if rt == tree.CurrentRootTree() {
		at = tree.GetActiveTree()
	}
	if at != nil {
		if e, ok := at.GetLeaf().(*editorleaf.Editorleaf); ok {
			return e, nil
		}
	}
	r := remoteFail(remote.ExitBufferNotFound, "the active leaf has no buffer")
	return nil, &r
}

// ----------------------------------------------------------------------
// Operations
// ----------------------------------------------------------------------

func remoteList() remote.Response {
	info := remote.InstanceInfo{PID: os.Getpid()}
	for _, w := range workspace.All() {
		wi := remote.WorkspaceInfo{Name: w.Name}
		for _, rt := range w.RootTrees {
			wi.RootTrees = append(wi.RootTrees, rt.Name)
		}
		info.Workspaces = append(info.Workspaces, wi)
	}
	return remote.Response{OK: true, Instance: &info}
}

// openRemoteFile shows f in e, at its position when one was given.
func openRemoteFile(e *editorleaf.Editorleaf, f remote.FileSpec) error {
	bss := editorleaf.BufferSets
	if bss == nil {
		return fmt.Errorf("no buffers")
	}
	if err := bss.Ensure(f.Path); err != nil {
		return err
	}
	if f.Line > 0 {
		bss.SetStartPosition(f.Path, f.Line, f.Col)
	}
	_, err := e.OpenFile(f.Path)
	return err
}

// remoteOpen handles "open" (files) and "switch" (no files): the target
// workspace and RootTree are created when missing and displayed.
func remoteOpen(req remote.Request) remote.Response {
	t, errResp := resolveRemoteTarget(req, true)
	if errResp != nil {
		return *errResp
	}
	if r := showRemoteTarget(t); r != nil {
		return *r
	}
	if len(req.Files) == 0 {
		return remote.Response{OK: true}
	}
	e, r := remoteEditor(t.rt)
	if r != nil {
		return *r
	}
	for _, f := range req.Files {
		if err := openRemoteFile(e, f); err != nil {
			return remoteFail(remote.ExitOperationFailed, "%s: %v", f.Path, err)
		}
	}
	return remote.Response{OK: true}
}

func remoteGetBuffer(req remote.Request) remote.Response {
	t, errResp := resolveRemoteTarget(req, false)
	if errResp != nil {
		return *errResp
	}
	var (
		data []byte
		err  error
	)
	if len(req.Files) > 0 {
		var found bool
		if bss := editorleaf.BufferSets; bss != nil {
			if eb := bss.Find(req.Files[0].Path); eb != nil {
				data, _, err = eb.Bytes()
				found = true
			}
		}
		if !found {
			return remoteFail(remote.ExitBufferNotFound, "%s is not open in ge", req.Files[0].Path)
		}
	} else {
		e, r := remoteEditor(t.rt)
		if r != nil {
			return *r
		}
		data, _, err = e.GetBytes()
	}
	if err != nil {
		return remoteFail(remote.ExitOperationFailed, "%v", err)
	}
	return remote.Response{OK: true, Data: data}
}

func remoteNewBuffer(req remote.Request) remote.Response {
	t, errResp := resolveRemoteTarget(req, true)
	if errResp != nil {
		return *errResp
	}
	if r := showRemoteTarget(t); r != nil {
		return *r
	}
	e, r := remoteEditor(t.rt)
	if r != nil {
		return *r
	}
	bss := editorleaf.BufferSets
	if bss == nil {
		return remoteFail(remote.ExitOperationFailed, "no buffers")
	}
	remoteScratchSeq++
	name := fmt.Sprintf("*remote-%d*", remoteScratchSeq)
	if err := bss.NewScratch(name, req.Data); err != nil {
		return remoteFail(remote.ExitOperationFailed, "%v", err)
	}
	if _, err := e.OpenFile(name); err != nil {
		return remoteFail(remote.ExitOperationFailed, "%v", err)
	}
	return remote.Response{OK: true}
}

// remoteEdit handles replace-buffer and insert. Neither creates a workspace,
// a RootTree or a file: the target must exist. With a file argument the
// file is shown in the active editor first and then edited.
func remoteEdit(req remote.Request) remote.Response {
	t, errResp := resolveRemoteTarget(req, false)
	if errResp != nil {
		return *errResp
	}
	if len(req.Files) > 0 {
		path := req.Files[0].Path
		bss := editorleaf.BufferSets
		if _, err := os.Stat(path); err != nil && (bss == nil || bss.Find(path) == nil) {
			return remoteFail(remote.ExitBufferNotFound, "%s does not exist and is not open in ge", path)
		}
	}
	if r := showRemoteTarget(t); r != nil {
		return *r
	}
	e, r := remoteEditor(t.rt)
	if r != nil {
		return *r
	}
	if len(req.Files) > 0 {
		if err := openRemoteFile(e, req.Files[0]); err != nil {
			return remoteFail(remote.ExitOperationFailed, "%s: %v", req.Files[0].Path, err)
		}
	}
	switch req.Op {
	case remote.OpReplaceBuffer:
		if err := e.ReplaceAllBytes(req.Data); err != nil {
			return remoteFail(remote.ExitOperationFailed, "%v", err)
		}
	default: // insert
		e.InsertString(string(req.Data))
	}
	return remote.Response{OK: true}
}
