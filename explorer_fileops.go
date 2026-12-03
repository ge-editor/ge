package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/explorerleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/killbuffer"
	"github.com/ge-editor/keychord"
)

// File operations of the explorer (keyset_explorerleaf.go):
//
//	Delete   delete the selected file or directory after asking; it goes to
//	         the trash when there is one, otherwise it asks again before
//	         deleting it for good
//	Insert   ask for a name and make a new file where the cursor is (in the
//	         selected directory, or next to the selected file); a name ending
//	         with "/" makes a directory
//	C-w      copy the full path of the selected row to the kill buffer
//
// Delete and Insert work in the Files mode; C-w also in the Search mode.

// explorerCopyPath copies the full path of the selected row to the kill
// buffer (and the clipboard).
func explorerCopyPath(ex *explorerleaf.ExplorerLeaf) {
	path, _, ok := ex.SelectedPath()
	if !ok {
		gecore.Echo.AddText("No file at the cursor")
		return
	}
	if err := killbuffer.KillBuffer.PushKillBuffer([][]byte{[]byte(path)}, []byte("\n")); err != nil {
		gecore.Echo.AddText("Copied " + path + " to the kill buffer (the clipboard: " + err.Error() + ")")
		return
	}
	gecore.Echo.AddText("Copied " + path)
}

// explorerFileMode returns the file mode of ex, or reports that the
// operation needs it.
func explorerFileMode(ex *explorerleaf.ExplorerLeaf, what string) *explorerleaf.FileMode {
	fm := ex.FileMode()
	if fm == nil {
		gecore.Echo.AddText(what + " works in the Files mode of the explorer")
	}
	return fm
}

// explorerInsertFile asks for a file name and makes the file in the
// directory under the cursor.
func explorerInsertFile(ex *explorerleaf.ExplorerLeaf) {
	fm := explorerFileMode(ex, "Insert")
	if fm == nil {
		return
	}
	dir := fm.InsertDir()
	if dir == "" {
		gecore.Echo.AddText("explorer: no directory to make the file in")
		return
	}

	mb := editorleaf.MinibufferManager()
	prompt := fmt.Sprintf("New file in %s/ (end with / for a directory): ", tildePath(dir))
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			name := strings.TrimSpace(string(bytes))
			mb.Close()
			if name == "" {
				return
			}
			path, err := fm.Create(dir, name)
			if err != nil {
				gecore.Echo.AddText(err.Error())
				return
			}
			gecore.Echo.AddText("Created " + path)
		})
	})
	mb.Start(session, nil)
}

// explorerDelete asks, then moves the selected file or directory to the
// trash. When there is no trash for it, it asks again before deleting it for
// good.
func explorerDelete(ex *explorerleaf.ExplorerLeaf) {
	fm := explorerFileMode(ex, "Delete")
	if fm == nil {
		return
	}
	path, isDir, ok := fm.Selected()
	if !ok {
		gecore.Echo.AddText("No file at the cursor")
		return
	}
	if fm.IsRoot(path) {
		gecore.Echo.AddText(tildePath(path) + " is a workspace directory; not deleted")
		return
	}

	what := "file " + tildePath(path)
	if isDir {
		what = "directory " + tildePath(path) + "/ and everything in it"
	}
	askYesNo(fmt.Sprintf("Delete %s? [y/n]: ", what), func() {
		err := fm.Delete(path, false)
		if err == nil {
			gecore.Echo.AddText("Moved to the trash: " + path)
			return
		}
		if !errors.Is(err, explorerleaf.ErrNoTrash) {
			gecore.Echo.AddText(err.Error())
			return
		}
		askYesNo(fmt.Sprintf("%v. Delete %s permanently? [y/n]: ", err, filepath.Base(path)), func() {
			if err := fm.Delete(path, true); err != nil {
				gecore.Echo.AddText(err.Error())
				return
			}
			gecore.Echo.AddText("Deleted " + path)
		})
	})
}

// askYesNo shows prompt in the minibuffer and calls yes on "y". "n" closes
// it; C-g cancels as everywhere.
func askYesNo(prompt string, yes func()) {
	mb := editorleaf.MinibufferManager()
	session := editorleaf.NewSession(prompt, func(km *keychord.RootNode, _ *editorleaf.Editorleaf) {
		km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
			switch ev.Str() {
			case "y", "Y":
				mb.Close()
				yes()
			case "n", "N":
				mb.Close()
			}
			return "", keychord.DispatchExecuted
		})
	})
	mb.Start(session, nil)
}

// tildePath shows the home directory as "~".
func tildePath(p string) string {
	if home := userHome(); home != "" && (p == home || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}
	return p
}
