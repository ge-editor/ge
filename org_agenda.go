// ge/org_agenda.go
//
// The Org agenda: ESC x org-agenda lists the entries of the Org files of the
// week from today (timestamps, SCHEDULED, DEADLINE; the deadlines coming and
// what is late on today), ESC x org-todo-list the open TODO entries. The
// list is filtered as it is typed; Enter opens the file at the entry.
//
// The agenda files are the .org files under the directories of the PathScope
// of the workspace for "agenda" (FeatureAgenda: the current workspace by
// default; ESC x workspace-set-scope changes it), and the Org files that are
// open, wherever they are. An Org file that is open is read from its buffer,
// saved or not.

package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/language/org"
	"github.com/ge-editor/utils"
)

// Limits of the search of the agenda files.
const (
	agendaMaxFiles    = 2000
	agendaMaxVisited  = 100000 // files and directories looked at: a scope of $HOME stays quick
	agendaMaxFileSize = 4 << 20
	agendaDays        = 7
)

func init() {
	excommand.RegisterGlobal(&Command{
		CommandName:        "org-agenda",
		CommandDescription: "The Org entries of the week from today: timestamps, scheduled, deadlines, what is late",
		Run: func(context.Context, []string) (bool, error) {
			showOrgAgenda(false)
			return true, nil
		},
	})
	excommand.RegisterGlobal(&Command{
		CommandName:        "org-todo-list",
		CommandDescription: "The Org entries with a TODO keyword that is not done",
		Run: func(context.Context, []string) (bool, error) {
			showOrgAgenda(true)
			return true, nil
		},
	})
}

// agendaFiles returns the agenda files, sorted: the .org files of the agenda
// scope, and the Org buffers that are open (in Org mode, or named .org),
// wherever their files are and also when they are not saved yet. Hidden
// directories (.git ...), node_modules and vendor are not looked into.
func agendaFiles() []string {
	seen := map[string]bool{}
	var files []string
	var openInfos []os.FileInfo // to know a file of the scope that is open by another name
	for _, path := range openOrgFiles() {
		if !seen[path] {
			seen[path] = true
			files = append(files, path)
			if fi, err := os.Stat(path); err == nil {
				openInfos = append(openInfos, fi)
			}
		}
	}
	isOpen := func(path string) bool {
		if len(openInfos) == 0 {
			return false
		}
		fi, err := os.Stat(path)
		if err != nil {
			return false
		}
		for _, oi := range openInfos {
			if os.SameFile(fi, oi) {
				return true
			}
		}
		return false
	}

	cur := workspace.Current()
	if cur == nil {
		sort.Strings(files)
		return files
	}
	visited := 0
	for _, root := range workspace.ScopeRoots(cur, cur.Scope(pathscope.FeatureAgenda)) {
		filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			visited++
			if visited > agendaMaxVisited || len(files) >= agendaMaxFiles {
				return filepath.SkipAll
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(name), ".org") {
				abs := absClean(path)
				if !seen[abs] && !isOpen(abs) { // an open one is listed already
					seen[abs] = true
					files = append(files, abs)
				}
			}
			return nil
		})
	}
	sort.Strings(files)
	return files
}

// openOrgFiles returns the paths of the open buffers that are Org files: in
// Org mode, or named .org.
func openOrgFiles() []string {
	if editorleaf.BufferSets == nil {
		return nil
	}
	var files []string
	for _, bs := range *editorleaf.BufferSets {
		if bs == nil || bs.EditBuffer == nil {
			continue
		}
		path := bs.GetPath()
		if path == "" {
			continue
		}
		isOrg := strings.EqualFold(filepath.Ext(path), ".org")
		if m := bs.GetLangMode(); m != nil && *m != nil && strings.EqualFold((*m).Name(), "org") {
			isOrg = true
		}
		if isOrg {
			files = append(files, absClean(path))
		}
	}
	return files
}

// absClean is the absolute, clean form of path, so that a file found in the
// scope and the same file open in a buffer are one agenda file.
func absClean(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// agendaRows returns the rows of an agenda file: from its buffer when it is
// open, else from the disk.
func agendaRows(path string) ([][]byte, bool) {
	if editorleaf.BufferSets != nil {
		if eb := editorleaf.BufferSets.Find(path); eb != nil {
			rows := eb.Rows()
			out := make([][]byte, rows.Length())
			for i := range out {
				out[i] = []byte((*rows)[i])
			}
			return out, true
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > agendaMaxFileSize {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	data = []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
	var rows [][]byte
	for _, l := range strings.Split(string(data), "\n") {
		rows = append(rows, []byte(l))
	}
	return rows, true
}

// showOrgAgenda shows the agenda of the week (or the TODO list) in a list.
func showOrgAgenda(todo bool) {
	editor := activeEditorleaf()
	if editor == nil {
		orgError(fmt.Errorf("The current pane is not an editor"))
		return
	}
	files := agendaFiles()
	if len(files) == 0 {
		orgError(fmt.Errorf("No Org files open or in the agenda scope (ESC x workspace-set-scope)"))
		return
	}
	var entries []org.Entry
	for _, f := range files {
		if rows, ok := agendaRows(f); ok {
			entries = append(entries, org.Entries(f, rows)...)
		}
	}

	type target struct {
		path string
		row  int
	}
	var lines, filters []string
	var targets []target
	short := func(path string) string {
		if rel, err := filepath.Rel(filepath.Dir(files[0]), path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
		return filepath.Base(path)
	}
	add := func(line string, e *org.Entry) {
		line += "  (" + short(e.Path) + ")"
		lines = append(lines, line)
		filters = append(filters, line)
		targets = append(targets, target{e.Path, e.Row})
	}

	prompt := "Agenda: "
	if todo {
		prompt = "TODO: "
		for _, e := range org.TodoList(entries) {
			add(e.Line(), e)
		}
	} else {
		now := time.Now()
		for _, it := range org.Agenda(entries, now, agendaDays, now) {
			day := it.Day.Format("Mon 01-02")
			if it.Day.Equal(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())) {
				day += "*" // today
			} else {
				day += " "
			}
			add(fmt.Sprintf("%s %-5s %-11s %s", day, it.Time, it.Kind, it.Entry.Line()), it.Entry)
		}
	}
	if len(lines) == 0 {
		if todo {
			gecore.Echo.AddText(fmt.Sprintf("No TODO entries in %d Org files", len(files)))
		} else {
			gecore.Echo.AddText(fmt.Sprintf("Nothing on the agenda this week (%d Org files)", len(files)))
		}
		return
	}

	pickFromList(prompt, "", filters, lines, func(i int) {
		t := targets[i]
		editor.SetMarkAtCursor()
		if !utils.IsSameFile(editor.GetPath(), t.path) {
			if _, err := editor.OpenFile(t.path); err != nil {
				orgError(err)
				return
			}
		}
		editor.SetRowsPos(editbuffer.RowsPos{RowIndex: t.row})
	})
}
