//go:build git

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/killbuffer"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/keychord"
)

// The lines that changed since the last git commit (-tags git).
//
// The text of the buffer, saved or not, is compared with the file of the
// commit HEAD, and the lines that differ are marked in the left cell of the
// line number area (the gutter marks of editorleaf):
//
//	green   a line that was added
//	amber   a line that was changed
//	red     lines that were deleted, in the lower half of the row above them
//	        (the upper half of the first row, if they were at the start)
//
// ESC x commands, for the marked place at the cursor:
//
//	git-hunk-show    show the source of the commit in the minibuffer;
//	                 there w copies it, r puts it back, q closes
//	git-hunk-copy    copy the source of the commit (kill buffer, clipboard)
//	git-hunk-revert  put the source of the commit back (one undo step)
//	git-refresh      read the commit again and compare again
//
// A file that git does not know (not in a repository, not committed yet)
// has no marks. The commit is read again when the repository changes (a
// commit, checkout ...): the time of .git/HEAD, .git/index and
// .git/logs/HEAD is looked at once a second. A file that is not UTF-8 is not
// compared properly, because git gives its bytes as they are.

var (
	gitColorAdded    = tcell.NewRGBColor(88, 166, 88)
	gitColorModified = tcell.NewRGBColor(224, 168, 56)
	gitColorDeleted  = tcell.NewRGBColor(214, 80, 80)
)

const (
	gitCheckInterval = time.Second     // how often the repository is looked at
	gitCommandLimit  = 3 * time.Second // for one run of git
)

// gitResult is what is known of the file of one buffer, at one moment. It is
// not changed once it is published (gitFileState.res): the draw reads it while
// the next one is made on a goroutine of its own.
type gitResult struct {
	path    string
	loaded  bool      // base, gitDir and fingerprint are read
	checked time.Time // when the fingerprint was looked at

	gitDir      string
	fingerprint string
	hasBase     bool
	base        []string // the lines of the file of HEAD

	// The comparison with the text of the buffer at this version. diffed is
	// false when the commit was read again but not compared yet.
	diffed  bool
	version uint64
	rowsLen int
	hunks   []lineHunk
	marks   [][2]tcell.Color // by row: the upper and the lower mark
}

// gitFileState is the latest gitResult of one buffer and the work under way.
//
// The draw (gitGutterProvider) only reads res. When res is out of date it
// starts one goroutine that runs git and the diff, and draws the old marks
// until the new ones are published; then the screen is drawn again. git and
// the diff used to run in the draw itself, holding uiMu: the screen and the
// keys waited for them (git up to gitCommandLimit, the diff after every
// edit).
type gitFileState struct {
	mu   sync.Mutex
	res  *gitResult
	busy bool   // a goroutine is making the next result
	seq  uint64 // the last computation started
	pub  uint64 // the computation res comes from

	// The text is compared again only once it has not changed for
	// gitTextSettle (editVersion, editSince): copying it (gitLines) is done
	// on the UI goroutine, and for a large file after every key it would
	// slow the typing down. waking: a timer draws again when it settles.
	editVersion uint64
	editSince   time.Time
	waking      bool
}

// gitTextSettle is how long the text must stay as it is before the marks
// are made for it again. Meanwhile the old ones are drawn.
const gitTextSettle = 300 * time.Millisecond

var gitStates = map[*editbuffer.EditBuffer]*gitFileState{} // UI goroutine only

// gitMarker is the data of the EventInterrupt posted when new marks were
// published, so that they are drawn.
const gitMarker = "ge-git-update"

func gitStateOf(eb *editbuffer.EditBuffer) *gitFileState {
	st := gitStates[eb]
	if st == nil {
		st = &gitFileState{}
		// Only the buffers of BufferSets are remembered: they are forgotten
		// when they are killed (gitBufferRemoved). Any other buffer (one
		// being killed, drawn once more) gets a state that is not kept, so
		// that the map never holds a buffer that is gone.
		if editorleaf.BufferSets != nil && editorleaf.BufferSets.BufferSet(eb) != nil {
			gitStates[eb] = st
		}
	}
	return st
}

// gitBufferRemoved forgets the state of a buffer that is killed. Without it
// the map would keep the whole buffer (its rows, its undo history) and the
// lines of its commit for as long as ge runs. A computation still running
// for it publishes into the forgotten state, which is harmless.
func gitBufferRemoved(eb *editbuffer.EditBuffer) {
	delete(gitStates, eb)
}

// gitLines is the text of the rows, for the diff (a copy: the rows are edited
// while the diff runs).
func gitLines(eb *editbuffer.EditBuffer) []string {
	rows := *eb.Rows()
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = string(r)
	}
	return lines
}

// current returns the result to draw with, and starts making the next one
// on a goroutine if this one is out of date. Called on the UI goroutine (the
// draw), for every row drawn: when nothing is to be done it only compares.
func (st *gitFileState) current(eb *editbuffer.EditBuffer) *gitResult {
	st.mu.Lock()
	defer st.mu.Unlock()
	res := st.res
	if st.busy {
		return res
	}

	now := time.Now()
	path := eb.GetPath()
	version, rowsLen := eb.Version(), len(*eb.Rows())
	textSame := res != nil && res.path == path && res.diffed &&
		res.version == version && res.rowsLen == rowsLen
	if textSame && now.Sub(res.checked) < gitCheckInterval {
		return res
	}

	// The text is copied only when it has to be compared again; a look at
	// the repository alone does not need it. After an edit it is copied once
	// the typing paused (the first marks of a file are made at once).
	var lines []string
	if !textSame {
		if res != nil && res.path == path && st.waitForSettle(version, now) {
			return res
		}
		lines = gitLines(eb)
	}
	st.seq++
	seq := st.seq
	st.busy = true
	go func() {
		next := computeGit(res, path, lines, version, rowsLen, false, now)
		st.mu.Lock()
		st.busy = false
		changed := st.publish(next, seq)
		st.mu.Unlock()
		if changed {
			postGitUpdate()
		}
	}()
	return res
}

// waitForSettle reports whether the text of version changed less than
// gitTextSettle ago; then a draw is asked for when it will have settled.
// st.mu is held.
func (st *gitFileState) waitForSettle(version uint64, now time.Time) bool {
	if st.editVersion != version {
		st.editVersion, st.editSince = version, now
	}
	wait := gitTextSettle - now.Sub(st.editSince)
	if wait <= 0 {
		return false
	}
	if !st.waking {
		st.waking = true
		time.AfterFunc(wait, func() {
			st.mu.Lock()
			st.waking = false
			st.mu.Unlock()
			postGitUpdate()
		})
	}
	return true
}

// now makes the result up to date at once (force: the commit is read again
// whatever it is) and returns it. For the commands, which act on the hunks.
func (st *gitFileState) now(eb *editbuffer.EditBuffer, force bool) *gitResult {
	st.mu.Lock()
	prev := st.res
	st.seq++
	seq := st.seq
	st.mu.Unlock()

	res := computeGit(prev, eb.GetPath(), gitLines(eb), eb.Version(), len(*eb.Rows()), force, time.Now())

	st.mu.Lock()
	changed := st.publish(res, seq)
	st.mu.Unlock()
	if changed {
		screen.ForceRedraw() // the gutter marks (see postGitUpdate)
	}
	return res
}

// publish makes res the current result unless a later computation was
// published already. It reports whether a draw is wanted: the marks may look
// different, or the commit was read again and the text is still to be
// compared with it (the next draw starts that). st.mu is held.
func (st *gitFileState) publish(res *gitResult, seq uint64) bool {
	if seq < st.pub {
		return false
	}
	old := st.res
	st.res, st.pub = res, seq
	return old == nil || !res.diffed || old.hasBase != res.hasBase || !sameMarks(old.marks, res.marks)
}

func sameMarks(a, b [][2]tcell.Color) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// postGitUpdate wakes the main loop, which then draws (see ge/main.go).
func postGitUpdate() {
	// The gutter marks are not part of what a pane compares to know whether
	// it has to draw again (they are not versioned): draw them all. The
	// marks are published before this, so a pane that took the generation
	// before it read the old marks sees a new one in the next frame.
	screen.ForceRedraw()
	// Dropped when the queue is full: the events in it are drawn anyway.
	screen.Get().Post(tcell.NewEventInterrupt(gitMarker))
}

// computeGit makes the result for the text lines (nil: the text did not
// change since prev, only the repository is looked at) of the file path,
// from prev (nil: nothing yet). It runs git, so it is not run while uiMu is
// held, except by the commands.
func computeGit(prev *gitResult, path string, lines []string, version uint64, rowsLen int, force bool, now time.Time) *gitResult {
	r := &gitResult{path: path, checked: now}
	if prev != nil && prev.path == path && prev.loaded && !force {
		r.loaded, r.gitDir, r.fingerprint = true, prev.gitDir, prev.fingerprint
		r.hasBase, r.base = prev.hasBase, prev.base
		if gitFingerprint(r.gitDir) != r.fingerprint {
			r.loaded = false
		}
	}
	reloaded := false
	if !r.loaded {
		r.loadBase()
		reloaded = true
	}

	if lines == nil {
		// The text is the one prev was compared with. If the commit is
		// the same, so are the marks; if not, they are shown until the
		// next draw compares again (diffed false).
		r.version, r.rowsLen = prev.version, prev.rowsLen
		r.hunks, r.marks = prev.hunks, prev.marks
		r.diffed = !reloaded
		return r
	}

	r.diffed, r.version, r.rowsLen = true, version, rowsLen
	if !r.hasBase {
		return r
	}
	r.hunks = diffLines(r.base, lines)
	r.marks = make([][2]tcell.Color, len(lines))
	for _, h := range r.hunks {
		if h.newCount == 0 { // deleted: between two rows
			row, half := h.newStart-1, 1
			if row < 0 {
				row, half = 0, 0
			}
			if row < len(r.marks) && r.marks[row][half] == tcell.ColorDefault {
				r.marks[row][half] = gitColorDeleted
			}
			continue
		}
		c := gitColorModified
		if h.oldCount == 0 {
			c = gitColorAdded
		}
		for row := h.newStart; row < h.newStart+h.newCount && row < len(r.marks); row++ {
			r.marks[row] = [2]tcell.Color{c, c}
		}
	}
	return r
}

// loadBase reads the file of HEAD.
func (st *gitResult) loadBase() {
	st.loaded, st.hasBase, st.base, st.gitDir, st.fingerprint = true, false, nil, "", ""
	if st.path == "" || !filepath.IsAbs(st.path) {
		return
	}
	dir, name := filepath.Split(st.path)
	out, err := gitOutput(dir, "rev-parse", "--git-dir")
	if err != nil {
		return // not in a repository, or no git
	}
	gd := strings.TrimSpace(string(out))
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(dir, gd)
	}
	st.gitDir = gd
	st.fingerprint = gitFingerprint(gd)

	blob, err := gitOutput(dir, "show", "HEAD:./"+name)
	if err != nil {
		return // not committed yet
	}
	st.base = splitCommitLines(string(blob))
	st.hasBase = true
}

// gitOutput runs git in dir.
func gitOutput(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCommandLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",  // do not touch the index
		"GIT_TERMINAL_PROMPT=0", // never ask for a password: fail
	)
	detachFromTerminal(cmd) // not in the terminal of ge
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// gitFingerprint changes when something is committed, checked out ...
func gitFingerprint(gitDir string) string {
	if gitDir == "" {
		return ""
	}
	var b strings.Builder
	for _, f := range []string{"HEAD", "index", filepath.Join("logs", "HEAD")} {
		if info, err := os.Stat(filepath.Join(gitDir, f)); err == nil {
			fmt.Fprintf(&b, "%s:%d:%d;", f, info.ModTime().UnixNano(), info.Size())
		}
	}
	return b.String()
}

// splitCommitLines splits a file into lines, without the line ends. The line
// end at the very end does not start another line.
func splitCommitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// hunkAt is the hunk that is marked at the row.
func (st *gitResult) hunkAt(row int) (lineHunk, bool) {
	for _, h := range st.hunks {
		if h.newCount > 0 {
			if row >= h.newStart && row < h.newStart+h.newCount {
				return h, true
			}
			continue
		}
		mark := max(h.newStart-1, 0) // where the mark of deleted lines is
		if row == mark {
			return h, true
		}
	}
	return lineHunk{}, false
}

// original are the lines of the commit of the hunk.
func (st *gitResult) original(h lineHunk) []string {
	return st.base[h.oldStart : h.oldStart+h.oldCount]
}

func gitGutterProvider(eb *editbuffer.EditBuffer, rowIndex int, marks *editorleaf.GutterMarks) {
	st := gitStateOf(eb).current(eb)
	if st == nil || rowIndex < 0 || rowIndex >= len(st.marks) {
		return
	}
	marks[editorleaf.GutterLeftTop] = st.marks[rowIndex][0]
	marks[editorleaf.GutterLeftBottom] = st.marks[rowIndex][1]
}

// ---- commands ----

// gitHunkAtCursor is the active editor and the hunk that is marked at its
// cursor.
func gitHunkAtCursor() (*editorleaf.Editorleaf, *gitResult, lineHunk, error) {
	var none lineHunk
	t := tree.GetActiveTree()
	if t == nil {
		return nil, nil, none, errors.New("there is no active window")
	}
	ed, ok := t.GetLeaf().(*editorleaf.Editorleaf)
	if !ok {
		return nil, nil, none, errors.New("the active window is not an editor")
	}
	eb := ed.EditBuffer()
	st := gitStateOf(eb).now(eb, false)
	if !st.hasBase {
		return nil, nil, none, errors.New("no commit to compare with: not in a git repository, or not committed yet")
	}
	h, ok := st.hunkAt(ed.CursorRowIndex())
	if !ok {
		return nil, nil, none, errors.New("no changed line here since the last commit")
	}
	return ed, st, h, nil
}

func gitCopy(lines []string) {
	rows := make([][]byte, len(lines))
	for i, l := range lines {
		rows[i] = []byte(l)
	}
	if err := killbuffer.KillBuffer.PushKillBuffer(rows, []byte("\n")); err != nil {
		gecore.Echo.AddText("Copied to the kill buffer (the clipboard: " + err.Error() + ")")
		return
	}
	gecore.Echo.AddText(fmt.Sprintf("Copied %d line(s) of the commit", len(lines)))
}

func gitRevert(ed *editorleaf.Editorleaf, st *gitResult, h lineHunk) error {
	lines := st.original(h)
	rows := make([][]byte, len(lines))
	for i, l := range lines {
		rows[i] = []byte(l)
	}
	if err := ed.ReplaceRows(h.newStart, h.newStart+h.newCount, rows); err != nil {
		return err
	}
	gecore.Echo.AddText("Put back the source of the commit (undo with C-/)")
	return nil
}

func gitHunkShow() error {
	ed, st, h, err := gitHunkAtCursor()
	if err != nil {
		return err
	}
	lines := append([]string(nil), st.original(h)...)
	text := strings.Join(lines, "\n")
	if h.oldCount == 0 {
		text = "(These lines were added since the last commit.)"
	}
	showGitOriginal(text,
		func() {
			if len(lines) > 0 {
				gitCopy(lines)
			}
		},
		func() {
			// The hunk may have moved while the viewer was open: ask again.
			if _, st2, h2, err := gitHunkAtCursor(); err == nil {
				err = gitRevert(ed, st2, h2)
				if err != nil {
					gecore.Echo.AddText(err.Error())
				}
			}
		})
	return nil
}

// showGitOriginal shows text in the minibuffer as a viewer, as the hover
// text is shown: it cannot be changed. w copies it (Alt+w and Esc w too), r puts
// it back (onRevert), Enter closes it (C-g too). The movement keys are those
// of the minibuffer.
func showGitOriginal(text string, onCopy, onRevert func()) {
	mb := editorleaf.MinibufferManager()

	session := editorleaf.NewSession("", func(km *keychord.RootNode, ed *editorleaf.Editorleaf) {
		view := keychord.NewRootNode()
		for _, k := range []string{"Enter"} {
			view.Bind(k).Do(func() { mb.Close() })
		}
		view.Bind("w").Do(onCopy)
		view.Bind("Alt+w").Do(onCopy)
		view.Bind("Esc", "w").Do(onCopy)
		view.Bind("r").Do(func() {
			mb.Close()
			onRevert()
		})

		view.Bind("Down").Do(ed.MoveCursorNextLine)
		view.Bind("Ctrl+N").Do(ed.MoveCursorNextLine)
		view.Bind("Up").Do(ed.MoveCursorPrevLine)
		view.Bind("Ctrl+P").Do(ed.MoveCursorPrevLine)
		view.Bind("Right").Do(ed.MoveCursorForward)
		view.Bind("Ctrl+F").Do(ed.MoveCursorForward)
		view.Bind("Left").Do(ed.MoveCursorBackward)
		view.Bind("Ctrl+B").Do(ed.MoveCursorBackward)
		view.Bind("PgDn").Do(ed.MoveViewHalfForward)
		view.Bind("Ctrl+V").Do(ed.MoveViewHalfForward)
		view.Bind("PgUp").Do(ed.MoveViewHalfBackward)
		view.Bind("Alt+v").Do(ed.MoveViewHalfBackward)
		view.Bind("Home").Do(ed.MoveCursorBeginningOfLine)
		view.Bind("Ctrl+A").Do(ed.MoveCursorBeginningOfLogicalLine)
		view.Bind("End").Do(ed.MoveCursorEndOfLine)
		view.Bind("Ctrl+E").Do(ed.MoveCursorEndOfLogicalLine)
		view.Bind("Esc", "<").Do(ed.MoveCursorBeginningOfFile)
		view.Bind("Esc", ">").Do(ed.MoveCursorEndOfFile)
		view.Bind("Alt+o").Do(ed.OpenURL)

		// The keys of the viewer are found ahead of the editor, which would
		// type what no key is bound to.
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			return viewerDispatch(view, ev)
		})
	})
	session.Usage = []string{"Git original", "w/M-w:copy", "r:revert", "Enter/C-g:close", "C-v/M-v:scroll", "M-o:open URL"}

	mb.Start(session, nil)
	mb.SetString(text)
	mb.Editor().MoveCursorBeginningOfFile()

	// The height of the minibuffer follows the number of rows of the text.
	overlay.OverlayManager().Layout(screen.Get().Rect)
}

func init() {
	editorleaf.RegisterGutterProvider(gitGutterProvider)
	buffer.OnRemove(gitBufferRemoved)

	excommand.RegisterGlobal(&Command{
		CommandName:        "git-hunk-show",
		CommandDescription: "Show the source of the last commit of the changed lines at the cursor (w: copy, r: put back)",
		Run: func(ctx context.Context, args []string) (bool, error) {
			return true, gitHunkShow()
		},
	})
	excommand.RegisterGlobal(&Command{
		CommandName:        "git-hunk-copy",
		CommandDescription: "Copy the source of the last commit of the changed lines at the cursor",
		Run: func(ctx context.Context, args []string) (bool, error) {
			_, st, h, err := gitHunkAtCursor()
			if err != nil {
				return true, err
			}
			if h.oldCount == 0 {
				return true, errors.New("these lines were added since the last commit: nothing to copy")
			}
			gitCopy(st.original(h))
			return true, nil
		},
	})
	excommand.RegisterGlobal(&Command{
		CommandName:        "git-hunk-revert",
		CommandDescription: "Put back the source of the last commit in the changed lines at the cursor",
		Run: func(ctx context.Context, args []string) (bool, error) {
			ed, st, h, err := gitHunkAtCursor()
			if err != nil {
				return true, err
			}
			return true, gitRevert(ed, st, h)
		},
	})
	excommand.RegisterGlobal(&Command{
		CommandName:        "git-refresh",
		CommandDescription: "Read the last commit again and mark the changed lines again",
		Run: func(ctx context.Context, args []string) (bool, error) {
			t := tree.GetActiveTree()
			if t == nil {
				return true, errors.New("there is no active window")
			}
			ed, ok := t.GetLeaf().(*editorleaf.Editorleaf)
			if !ok {
				return true, errors.New("the active window is not an editor")
			}
			eb := ed.EditBuffer()
			gitStateOf(eb).now(eb, true)
			gecore.Echo.AddText("Git: compared with the last commit again")
			return true, nil
		},
	})
}
