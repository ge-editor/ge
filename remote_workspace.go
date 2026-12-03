package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/remote"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/utils"
)

// "ge-remote --work X": X is the name of a workspace ("hyo") or the file of
// one ("hyo.ge-workspace", relative to the directory ge-remote was run in).
// A workspace that is not open yet is not always a new one: when its file
// exists, it is loaded, so its RootTrees come back, and its file is known (the
// quit does not ask for one).

// remoteWorkFile returns the absolute path that work names when work is the
// file of a workspace (it ends with ".ge-workspace"), and "" when it is a
// name. A relative path is relative to cwd, the directory of the request.
func remoteWorkFile(work, cwd string) string {
	if !strings.HasSuffix(strings.ToLower(work), workspace.FileExt) {
		return ""
	}
	p := expandTilde(work)
	if !filepath.IsAbs(p) && cwd != "" {
		p = filepath.Join(cwd, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return p
}

// workspaceNameOfFile is the name of the workspace whose file is path: the
// name of the file without ".ge-workspace" ("/p/hyo.ge-workspace" is "hyo").
func workspaceNameOfFile(path string) string {
	base := filepath.Base(path)
	if strings.HasSuffix(strings.ToLower(base), workspace.FileExt) {
		base = base[:len(base)-len(workspace.FileExt)]
	}
	return base
}

// remoteNamedFile returns <cwd>/<name>.ge-workspace when that file exists, and
// "" otherwise.
func remoteNamedFile(name, cwd string) string {
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	p := filepath.Join(cwd, name+workspace.FileExt)
	if utils.ExistsFile(p) {
		return p
	}
	return ""
}

// findWorkspaceByFile returns the open workspace whose file is path, or nil.
func findWorkspaceByFile(path string) *workspace.Workspace {
	for _, w := range workspace.All() {
		if w.FilePath != "" && utils.IsSameFile(w.FilePath, path) {
			return w
		}
	}
	return nil
}

// resolveRemoteWorkspace finds the workspace that "--work work" of a request
// names, in this order:
//
//  1. an open workspace: the one whose file is work (when work is a file), or
//     the one that is called work (a name)
//  2. with create: the file of the workspace, when it exists, is loaded; for
//     a name it is <cwd>/<name>.ge-workspace
//  3. with create: a new workspace, called work (a file: its name without the
//     extension), in the directory cwd; for a file it will be saved in it
//
// created is true when this call opened the workspace (loaded or new), which
// the caller closes again if it cannot go on. When the workspace cannot be
// had, err says why and code is the exit code for it.
func resolveRemoteWorkspace(work, cwd string, create bool) (w *workspace.Workspace, created bool, code remote.ExitCode, err error) {
	file := remoteWorkFile(work, cwd)
	name := work
	if file != "" {
		// "my.proj.ge-workspace" is the workspace "my_proj": a name has no ".".
		name = workspace.SanitizeName(workspaceNameOfFile(file))
	}

	if file != "" {
		w = findWorkspaceByFile(file)
		if w == nil && !utils.ExistsFile(file) {
			w = workspace.Find(name) // one of that name that has no such file yet
		}
	} else {
		w = workspace.Find(name)
	}
	if w != nil {
		return w, false, 0, nil
	}
	if !create {
		return nil, false, remote.ExitWorkspaceNotFound, fmt.Errorf("workspace %q not found", work)
	}

	path := file
	if path == "" {
		path = remoteNamedFile(name, cwd)
	}
	if path != "" && utils.ExistsFile(path) {
		lw, e := workspace.LoadFile(path)
		if e != nil {
			return nil, false, remote.ExitOperationFailed, fmt.Errorf("%s: %w", path, e)
		}
		workspace.MarkSaved(lw) // just read: not written until it changes
		return lw, true, 0, nil
	}

	if e := workspace.ValidateName("workspace", name); e != nil {
		return nil, false, remote.ExitInvalidArgument, e
	}
	dir := cwd
	if dir == "" {
		dir, _ = os.Getwd()
	}
	nw, e := workspace.New(name, []string{dir})
	if e != nil {
		return nil, false, remote.ExitOperationFailed, e
	}
	if file != "" {
		if e := nw.SetFile(file); e != nil {
			_ = nw.Close()
			return nil, false, remote.ExitOperationFailed, e
		}
	}
	return nw, true, 0, nil
}
