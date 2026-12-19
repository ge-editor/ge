package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/locale"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// The buffer list (C-x C-b): switch the buffer of the active pane.
//
// The open buffers come first, then the closed buffers (the files that were
// open but not shown when a workspace was left, editorleaf/
// workspace_closed_buffers.go); each part the most recently used first, the
// better matches of the text filter first.
//
// Which buffers are listed is the PathScope of the list (feature "buffers",
// Current when nothing is configured, also in the default workspace), changed
// with a command in the filter input as in the Mark list (mark_scope.go):
//
//	|current     the buffers of the current workspace
//	|workspaces  those of every open workspace but the default one
//	|all         those of every open workspace
//	|dirty       only the open buffers with changes not saved (no closed
//	             ones); typed again it shows all of them again. It is kept
//	             while the list is open.
//
// An open buffer is of the workspaces it was shown in (not of directories);
// a buffer of no workspace (read for an LSP rename, for example) is listed
// when its path is in the scope (always with |all). The closed buffers are
// those of the workspaces of the scope; the lists of workspaces that are not
// open are not shown.
//
// A row is
//
//	MM [workspace] name  directory
//
// MM is the state of the buffer as in the mode line; a closed buffer has a
// blank second character ("  ", "% ", "R ", "DD"). The workspace column is
// shown when the scope is not current: the display names of the workspaces
// of the buffer ("a/ge" for two workspaces named ge), "-" for a buffer of no
// workspace.
//
// Keys: Enter switches to an open buffer (it becomes one of this workspace
// too) and opens a closed one again; Enter on a closed file that is gone
// removes it from the list. Delete and C-d close an open buffer of this
// workspace, or of no workspace, after a y/n (C-x k on it), only tell about
// an open buffer of another workspace, and remove a closed buffer from the
// list of its workspace. Tab completes a command.

// bufferDirtyCommand is the filter command that shows only the buffers with
// changes not saved.
const bufferDirtyCommand = "dirty"

// bufferRow is one row of the buffer list.
type bufferRow struct {
	// An open buffer: eb and the workspaces it is of (none: of no
	// workspace).
	eb     *editbuffer.EditBuffer
	owners []*workspace.Workspace

	// A closed buffer (eb is nil): its file and the workspace whose list it
	// is in.
	path string
	ws   *workspace.Workspace

	label string // the workspace column ("" when it is not shown)
}

func (r bufferRow) closed() bool { return r.eb == nil }

// matchName is what the text filter is matched with, as in Alt+p: the path
// of a file, the name of a buffer that is not a file ("unnamed").
func (r bufferRow) matchName() string {
	if r.closed() {
		return r.path
	}
	name := r.eb.GetPath()
	if name == "" || !filepath.IsAbs(name) {
		name = r.eb.GetBase()
	}
	return name
}

// matchRank is the rank of the row for the text filter (quickOpenMatchRank);
// the workspace column matches too.
func (r bufferRow) matchRank(filter string) int {
	rank := quickOpenMatchRank(r.matchName(), filter)
	if rank < 0 && r.label != "" {
		rank = utils.MatchTermRank(r.label, filter)
	}
	return rank
}

// bufferListScope is the scope of the buffer list: the PathScope of the Mark
// list and recent-open (listScope) and the |dirty command.
type bufferListScope struct {
	*listScope
	dirty bool
}

func newBufferListScope(mb *editorleaf.MinibufferManagerStruct) *bufferListScope {
	return &bufferListScope{listScope: newListScope(pathscope.FeatureBuffers, mb)}
}

// bufferListCommands are the commands of the filter input: the scopes, then
// |dirty.
func bufferListCommands() []string {
	var names []string
	for _, k := range pathscope.Kinds() {
		names = append(names, string(k))
	}
	return append(names, bufferDirtyCommand)
}

// matchCommands returns the commands that start with name (case ignored); a
// command typed in full is the only match.
func matchCommands(name string) []string {
	name = strings.ToLower(strings.TrimSpace(name))
	var found []string
	for _, c := range bufferListCommands() {
		if c == name {
			return []string{c}
		}
		if strings.HasPrefix(c, name) {
			found = append(found, c)
		}
	}
	return found
}

// apply runs the filter input as a command when it is one (see listScope.apply)
// and reports whether it was. |dirty switches the filter of the changed
// buffers; the others are the scopes.
func (s *bufferListScope) apply() bool {
	bytes, _, _ := s.mb.GetBytes()
	_, name, isCommand := parseMarkInput(string(bytes))
	if !isCommand {
		return false
	}
	if found := matchCommands(name); len(found) == 1 && found[0] == bufferDirtyCommand {
		s.dirty = !s.dirty
		s.mb.SetStringAtEnd("")
		return true
	}
	return s.listScope.apply()
}

// tab completes a command that has one candidate ("|d" -> "|dirty"), and
// reports whether Tab was used (see listScope.tab).
func (s *bufferListScope) tab() bool {
	bytes, _, _ := s.mb.GetBytes()
	_, name, isCommand := parseMarkInput(string(bytes))
	if !isCommand {
		return false
	}
	if found := matchCommands(name); len(found) == 1 {
		s.mb.SetStringAtEnd(scopeInputPrefix + found[0])
	}
	return true
}

// showStatus shows the state of the list in the echo line: the scope, the
// numbers of open and closed buffers listed out of those of all the open
// workspaces, |dirty when it is on, and the commands while one is typed.
//
//	scope: current  open 5/12  closed 3/7
//	scope: all  open 2/12  closed 0/7  |dirty  |all |workspaces |current |dirty
func (s *bufferListScope) showStatus(openIn, openTotal, closedIn, closedTotal int, typingCommand bool) {
	if !s.mb.IsActive() {
		return
	}
	text := fmt.Sprintf("scope: %s  open %d/%d  closed %d/%d",
		s.session.Kind(), openIn, openTotal, closedIn, closedTotal)
	if s.dirty {
		text += "  " + scopeInputPrefix + bufferDirtyCommand
	}
	if typingCommand {
		var cands []string
		for _, c := range bufferListCommands() {
			cands = append(cands, scopeInputPrefix+c)
		}
		text += "  " + strings.Join(cands, " ")
	}
	gecore.Echo.SetText(text)
	if s.notice != "" {
		gecore.Echo.AddText("⚠" + s.notice).WithStyle(theme.ColorEchoRed)
		s.notice = ""
	}
}

// bufferListUsage is what the echo line shows while the buffer list is open:
// the keys bound in openBufferList.
func bufferListUsage() []string {
	return []string{
		"Buffers",
		"Up/Down:select", "Enter:switch/reopen",
		"Delete/C-d:kill buffer/remove closed",
		"Tab:complete |scope |dirty",
		"C-g:quit",
	}
}

// bufferListRows returns the rows of the scope (before the text filter), and
// the numbers of all the open and closed buffers of the open workspaces.
func bufferListRows(s *bufferListScope) (open, closed []bufferRow, openTotal, closedTotal int) {
	kind := s.session.Kind()
	scopeWs := workspace.ScopeWorkspaces(s.w, kind)
	inScope := map[*workspace.Workspace]bool{}
	for _, w := range scopeWs {
		inScope[w] = true
	}
	matcher := s.Matcher()

	listed := editorleaf.ListBuffers()
	openTotal = len(listed)
	var openEBs []*editbuffer.EditBuffer
	for _, lb := range listed {
		in := kind == pathscope.All
		if !in && len(lb.Workspaces) == 0 {
			in = matcher.Match("", lb.EditBuffer.GetPath())
		}
		for _, w := range lb.Workspaces {
			in = in || inScope[w]
		}
		if !in {
			continue
		}
		openEBs = append(openEBs, lb.EditBuffer)
		if s.dirty && !lb.EditBuffer.IsDirtyFlag() {
			continue
		}
		open = append(open, bufferRow{eb: lb.EditBuffer, owners: lb.Workspaces})
	}

	closedTotal = len(editorleaf.ListClosedBuffers(workspace.All(), nil))
	if !s.dirty {
		// The current workspace first.
		ws := scopeWs
		if s.w != nil && slices.Contains(ws, s.w) {
			ws = append([]*workspace.Workspace{s.w}, slices.DeleteFunc(slices.Clone(ws), func(w *workspace.Workspace) bool { return w == s.w })...)
		}
		for _, lc := range editorleaf.ListClosedBuffers(ws, openEBs) {
			closed = append(closed, bufferRow{path: lc.Path, ws: lc.Workspace})
		}
	}

	if kind != pathscope.Current {
		labelBufferRows(open, closed)
	}
	return open, closed, openTotal, closedTotal
}

// workspaceDisplayNames returns the display names of the open workspaces
// (workspace.DisplayNames: "a/ge" for two workspaces named ge).
func workspaceDisplayNames() map[*workspace.Workspace]string {
	all := workspace.All()
	names := workspace.DisplayNames(workspace.OpenRefs()) // in the order of All
	nameOf := make(map[*workspace.Workspace]string, len(all))
	for i, w := range all {
		if i < len(names) {
			nameOf[w] = names[i]
		}
	}
	return nameOf
}

// ownersLabel is the workspace column of an open buffer: the names of its
// workspaces, "-" for a buffer of no workspace.
func ownersLabel(owners []*workspace.Workspace, nameOf map[*workspace.Workspace]string) string {
	var ns []string
	for _, w := range owners {
		ns = append(ns, nameOf[w])
	}
	if len(ns) == 0 {
		return "-"
	}
	return strings.Join(ns, ",")
}

// labelBufferRows sets the workspace column of the rows.
func labelBufferRows(open, closed []bufferRow) {
	nameOf := workspaceDisplayNames()
	for i := range open {
		open[i].label = ownersLabel(open[i].owners, nameOf)
	}
	for i := range closed {
		closed[i].label = nameOf[closed[i].ws]
	}
}

// formatBufferRows formats the rows for a popup of width cells (state mark
// included).
func formatBufferRows(rows []bufferRow, width int) []string {
	n := len(rows)
	names := make([]string, 0, n)
	dirs := make([]string, 0, n)
	marks := make([]string, 0, n)
	labeled := false
	for _, r := range rows {
		if r.closed() {
			names = append(names, filepath.Base(r.path))
			dirs = append(dirs, filepath.Dir(r.path))
			marks = append(marks, editorleaf.ClosedBufferStateMark(r.ws, r.path))
		} else {
			names = append(names, r.eb.GetBase())
			dir := ""
			if path := r.eb.GetPath(); path != "" {
				dir = filepath.Dir(path)
			}
			dirs = append(dirs, dir)
			marks = append(marks, r.eb.StateMark())
		}
		labeled = labeled || r.label != ""
	}
	width -= stateMarkWidth
	if !labeled {
		return withStateMarks(marks, nameDirLines(names, dirs, width))
	}

	// "[workspace] name  directory", the workspace column aligned.
	wsCols := make([]string, n)
	wsW := 0
	for i, r := range rows {
		wsCols[i] = "[" + truncWorkspaceLabel(r.label, markWorkspaceMax) + "]"
		wsW = max(wsW, textWidth(wsCols[i]))
	}
	lines := nameDirLines(names, dirs, max(width-wsW-1, 1))
	for i := range lines {
		lines[i] = padRight(wsCols[i], wsW) + " " + lines[i]
	}
	return withStateMarks(marks, lines)
}

// openBufferList opens the buffer list for editor, the active pane.
func openBufferList(editor *editorleaf.Editorleaf) {
	mb := editorleaf.MinibufferManager()
	pm := manager.NewPopupmenuManager()

	close := func() {
		mb.Close()
		pm.Close()
	}

	scope := newBufferListScope(mb)
	paneWs := editorleaf.PaneWorkspace(editor)

	// The rows shown, in the order of the popup: the open buffers, then the
	// closed ones.
	var rows []bufferRow
	var openCount int

	updateItems := func() []string {
		filter, typingCommand := scope.input()
		open, closed, openTotal, closedTotal := bufferListRows(scope)

		rank := func(list []bufferRow) []bufferRow {
			var out []bufferRow
			for _, i := range utils.RankIndexes(len(list), 0, func(i int) int {
				return list[i].matchRank(filter)
			}) {
				out = append(out, list[i])
			}
			return out
		}
		open, closed = rank(open), rank(closed)
		rows = append(append(rows[:0], open...), closed...)
		openCount = len(open)
		scope.showStatus(len(open), openTotal, len(closed), closedTotal, typingCommand)

		if len(open) == 1 && len(closed) == 0 && utils.IsSameFile(open[0].eb.GetPath(), filter) {
			return []string{}
		}
		return formatBufferRows(rows, popupTextWidth())
	}

	refresh := func() { pm.SetItems(updateItems()) }

	selected := func() (bufferRow, bool) {
		index, _ := pm.GetItem()
		if index < 0 || index >= len(rows) {
			return bufferRow{}, false
		}
		return rows[index], true
	}

	// removeClosed takes a closed buffer out of the list of its workspace;
	// the list stays open.
	removeClosed := func(r bufferRow, why string) {
		if err := editorleaf.RemoveClosedBuffer(r.ws, r.path); err != nil {
			gelog.Error("closed buffers: save", "err", err)
			gecore.Echo.AddText("Cannot save the list of closed buffers: " + err.Error()).WithStyle(theme.ColorEchoRed)
		} else if why != "" {
			gecore.Echo.AddText(why).WithStyle(theme.ColorEchoYellow)
		}
		refresh()
	}

	bindPmKeymap := func(km *keychord.RootNode) {
		km.Bind("Tab").Do(func() {
			if !scope.tab() {
				mb.Editor().InsertTab()
			}
		})

		km.Bind("Enter").Do(func() {
			if scope.apply() {
				return // the list is rebuilt by the update after the key
			}
			r, ok := selected()
			if !ok {
				gelog.Error("Out of buffer index", "rows", len(rows), "open", openCount)
				return
			}
			if !r.closed() {
				// By the buffer, not by its path: every workspace has an
				// "unnamed" of its own, and a path finds the first one.
				editor.SwitchToBuffer(r.eb)
				close()
				return
			}
			if _, err := os.Stat(r.path); err != nil {
				// A file that is gone is removed from the list, which stays
				// open so that another row can be chosen.
				removeClosed(r, fmt.Sprintf("File not found, removed from the list: %s", r.path))
				return
			}
			close()
			if _, err := editor.OpenFile(r.path); err != nil {
				gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
			}
		})

		// Delete and C-d: see the top of this file. With nothing listed they
		// delete a character of the filter as usual.
		deleteRow := func() {
			r, ok := selected()
			switch {
			case !ok:
				mb.Editor().DeleteRune()
			case r.closed():
				removeClosed(r, "")
			case len(r.owners) > 0 && !slices.Contains(r.owners, paneWs):
				// Closing is per workspace (Kill): a buffer of another
				// workspace is closed there.
				names := ownersLabel(r.owners, workspaceDisplayNames())
				gecore.Echo.AddText(fmt.Sprintf("%s is a buffer of another workspace (%s); not closed here",
					r.eb.GetBase(), names)).WithStyle(theme.ColorEchoYellow)
			default:
				eb := r.eb
				close()
				prompt := fmt.Sprintf("Kill buffer %s? ", eb.GetBase())
				editorleaf.AskAnswer(prompt, editorleaf.YesNo, func(a locale.Answer) {
					if a != locale.AnswerYes {
						return
					}
					// C-x k on it: it is shown here first, so that a
					// modified buffer is asked about as usual, and the pane
					// goes back to the buffer it showed before.
					editor.SwitchToBuffer(eb)
					killEditorBuffer(editor)
				})
			}
		}
		km.Bind("Delete").Do(deleteRow)
		km.Bind("Ctrl+D").Do(deleteRow)
	}

	// The keys of the popup are bound in the minibuffer's keymap.
	pm.Start(popupmenu.NewSession([]string{}, nil))

	if !mb.IsActive() {
		mbSession := editorleaf.NewSession("Switch buffer to: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			pm.SetItems(updateItems()) // here, need first layout drawing.
			KeysetMinibufferCommon(km, miniEditor)
			bindPmKeymap(km)
		})
		mbSession.Usage = bufferListUsage()
		mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
			refresh()
		})

		mb.SetBytes([]byte{}) // Clear minibuffer content
		// The minibuffer is active only now: show the state in the echo line.
		refresh()
	}
}
