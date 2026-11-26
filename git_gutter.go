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
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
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

// gitFileState is what is known of the file of one buffer.
type gitFileState struct {
	path    string
	loaded  bool      // base, gitDir and fingerprint are read
	checked time.Time // when the fingerprint was looked at

	gitDir      string
	fingerprint string
	hasBase     bool
	base        []string // the lines of the file of HEAD

	// The comparison with the text of the buffer at this version.
	cached  bool
	version uint64
	rowsLen int
	hunks   []lineHunk
	marks   [][2]tcell.Color // by row: the upper and the lower mark
}

var gitStates = map[*editbuffer.EditBuffer]*gitFileState{}

// gitState is the state of eb, up to date.
func gitState(eb *editbuffer.EditBuffer) *gitFileState {
	st := gitStates[eb]
	if st == nil {
		st = &gitFileState{}
		gitStates[eb] = st
	}
	st.update(eb, false)
	return st
}

// update reads the commit if that is needed (force: whatever it is), and
// compares again if the text changed.
func (st *gitFileState) update(eb *editbuffer.EditBuffer, force bool) {
	now := time.Now()
	path := eb.GetPath()
	if path != st.path {
		st.path, st.loaded = path, false
	}
	if st.loaded && now.Sub(st.checked) >= gitCheckInterval {
		st.checked = now
		if gitFingerprint(st.gitDir) != st.fingerprint {
			st.loaded = false
		}
	}
	if force || !st.loaded {
		st.loadBase()
		st.checked = now
		st.cached = false
	}

	rows := *eb.Rows()
	version := eb.Version()
	if st.cached && st.version == version && st.rowsLen == len(rows) {
		return
	}
	st.cached, st.version, st.rowsLen = true, version, len(rows)
	st.hunks, st.marks = nil, nil
	if !st.hasBase {
		return
	}

	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = string(r)
	}
	st.hunks = diffLines(st.base, lines)
	st.marks = make([][2]tcell.Color, len(lines))
	for _, h := range st.hunks {
		if h.newCount == 0 { // deleted: between two rows
			row, half := h.newStart-1, 1
			if row < 0 {
				row, half = 0, 0
			}
			if row < len(st.marks) && st.marks[row][half] == tcell.ColorDefault {
				st.marks[row][half] = gitColorDeleted
			}
			continue
		}
		c := gitColorModified
		if h.oldCount == 0 {
			c = gitColorAdded
		}
		for r := h.newStart; r < h.newStart+h.newCount && r < len(st.marks); r++ {
			st.marks[r] = [2]tcell.Color{c, c}
		}
	}
}

// loadBase reads the file of HEAD.
func (st *gitFileState) loadBase() {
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
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0") // do not touch the index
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
func (st *gitFileState) hunkAt(row int) (lineHunk, bool) {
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
func (st *gitFileState) original(h lineHunk) []string {
	return st.base[h.oldStart : h.oldStart+h.oldCount]
}

func gitGutterProvider(eb *editbuffer.EditBuffer, rowIndex int, marks *editorleaf.GutterMarks) {
	st := gitState(eb)
	if rowIndex < 0 || rowIndex >= len(st.marks) {
		return
	}
	marks[editorleaf.GutterLeftTop] = st.marks[rowIndex][0]
	marks[editorleaf.GutterLeftBottom] = st.marks[rowIndex][1]
}

// ---- commands ----

// gitHunkAtCursor is the active editor and the hunk that is marked at its
// cursor.
func gitHunkAtCursor() (*editorleaf.Editorleaf, *gitFileState, lineHunk, error) {
	var none lineHunk
	t := tree.GetActiveTree()
	if t == nil {
		return nil, nil, none, errors.New("there is no active window")
	}
	ed, ok := t.GetLeaf().(*editorleaf.Editorleaf)
	if !ok {
		return nil, nil, none, errors.New("the active window is not an editor")
	}
	st := gitState(ed.EditBuffer())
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

func gitRevert(ed *editorleaf.Editorleaf, st *gitFileState, h lineHunk) error {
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
			view.Dispatch(ev)
			return "", keychord.DispatchExecuted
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
			st := gitStates[eb]
			if st == nil {
				st = &gitFileState{}
				gitStates[eb] = st
			}
			st.update(eb, true)
			gecore.Echo.AddText("Git: compared with the last commit again")
			return true, nil
		},
	})
}
