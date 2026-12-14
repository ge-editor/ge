package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ge-editor/gecore/workspace"
)

// findFileStartDir is the directory that Find file (C-x C-f) starts in, the
// first of these that can be used (see usableDir):
//
//  1. last: the directory of the file that Find file opened last in the
//     workspace
//  2. when there is no last directory (or it cannot be used):
//     a. the directory of the file being edited, when that file is on the
//     disk (current is its path; "" for a buffer that has no file)
//     b. the directories of the workspace, the first one that can be used
//  3. cwd, the working directory of the process, whether it can be used or not
//
// last, current and the dirs may be written with "~".
func findFileStartDir(last, current string, dirs []string, cwd string) string {
	if dir := expandTilde(last); last != "" && usableDir(dir) {
		return dir
	}
	if dir := fileDirOnDisk(current); dir != "" {
		return dir
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		dir = expandTilde(dir)
		if usableDir(dir) {
			return dir
		}
	}
	return cwd
}

// fileDirOnDisk returns the directory of the file path when the file exists
// on the disk (a file that is not saved yet, a new buffer and a file that was
// removed do not) and its directory can be used; "" otherwise.
func fileDirOnDisk(path string) string {
	if path == "" {
		return ""
	}
	path = expandTilde(path)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(abs)
	if !usableDir(dir) {
		return ""
	}
	return dir
}

// usableDir tells whether dir is a directory (a symbolic link to one is) that
// can be listed. A directory that was removed, a file and a directory that
// cannot be read are not usable.
func usableDir(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	// Opening is not enough on some systems: try to read an entry (an empty
	// directory answers io.EOF, which is fine).
	if _, err := f.Readdirnames(1); err != nil && err != io.EOF {
		return false
	}
	return true
}

// currentFindFileStartDir is findFileStartDir for the current workspace and
// for the file being edited, editorPath (the path of its buffer).
func currentFindFileStartDir(editorPath string) string {
	cwd, _ := os.Getwd()
	w := workspace.Current()
	if w == nil {
		return findFileStartDir("", editorPath, nil, cwd)
	}
	return findFileStartDir(w.LastFindFileDir(), editorPath, w.Directories, cwd)
}

// rememberFindFileDir records the directory of fsPath, a file that Find file
// opened, as where the next Find file of the current workspace starts. It is
// the directory the file was found in, after the moves in the minibuffer; a
// file that does not exist yet (a new one) counts as well.
func rememberFindFileDir(fsPath string) {
	w := workspace.Current()
	if w == nil {
		return
	}
	abs, err := filepath.Abs(physicalPath(fsPath))
	if err != nil {
		return
	}
	w.SetLastFindFileDir(filepath.Dir(abs))
}

// physicalPath resolves the ".." of path as the file system does, which is how
// Find file lists the directories: "link/.." is the parent of the directory
// that link points to, not the directory that has link (filepath.Clean and
// filepath.Abs, which work on the text). Only the directory part is resolved,
// since the file may not exist yet (a new one), and only when it has a "..":
// the symbolic links of the other paths stay as they are written.
func physicalPath(path string) string {
	dir, name := filepath.Split(path)
	if !hasDotDot(dir) {
		return path
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return path
	}
	return filepath.Join(real, name)
}

// hasDotDot reports whether one of the elements of path is "..".
func hasDotDot(path string) bool {
	for _, elem := range strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == filepath.Separator
	}) {
		if elem == ".." {
			return true
		}
	}
	return false
}
