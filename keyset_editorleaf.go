package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/buffer"
	"github.com/ge-editor/editorleaf/mark"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/manager"
	"github.com/ge-editor/gecore/marks"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/popupmenu"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/locale"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

func KeysetEditorleaf(km *keychord.RootNode, editor *editorleaf.Editorleaf) {
	KeysetEditorleafCommon(km, editor)

	km.Bind("Enter").Do(editor.Autoindent)

	// Folding (editorleaf/fold.go): C-c @, as hideshow and outline-minor-mode
	// of Emacs. Also ESC x fold-*.
	km.Bind("Ctrl+C", "@", "Ctrl+C").Do(editor.FoldToggle)
	km.Bind("Ctrl+C", "@", "Ctrl+H").Do(editor.FoldHide)
	km.Bind("Ctrl+C", "@", "Backspace").Do(editor.FoldHide) // a terminal may send C-h as BS
	km.Bind("Ctrl+C", "@", "Ctrl+S").Do(editor.FoldShow)
	km.Bind("Ctrl+C", "@", "Ctrl+T").Do(editor.FoldHideAll)
	km.Bind("Ctrl+C", "@", "Ctrl+A").Do(editor.FoldShowAll)
	for n := 1; n <= 9; n++ {
		km.Bind("Ctrl+C", "@", strconv.Itoa(n)).Do(func() { editor.FoldLevel(n) })
	}

	// Quick open (after Ctrl+P of VS Code): files, and @name for the
	// definitions of this file type. See quickopen.go.
	// (The command palette that was here only went to a line number, which
	// Alt+g does.)
	km.Bind("Alt+p").Do(func() {
		startQuickOpen(editor)
	})

	km.Bind("Ctrl+X", "Ctrl+S").Do(func() {
		if !editor.IsDirtyFlag() {
			gecore.Echo.AddText("(No changes need to be saved)")
		} else {
			editor.SaveFile()
		}
	})

	// C-x s: save all the modified buffers (ESC x save-all). Asks only for a
	// file changed on disk and for an unusual new file name.
	km.Bind("Ctrl+X", "s").Do(editorleaf.SaveAllBuffers)

	// C-x C-q: make the buffer read-only or editable again, as Emacs
	// (ESC x read-only). The file and its permission are not changed.
	km.Bind("Ctrl+X", "Ctrl+Q").Do(func() { runExCommand(editor, "read-only") })

	// A design that requires importing the UI, as below, is not allowed:
	// import
	// The Session (gecore.Session) must not look at the UI state.
	km.Bind("Ctrl+S").Do(func() {
		startSearch(editor)
	})
	km.Bind("Ctrl+R").Do(func() {
		startSearch(editor)
	})

	km.Bind("Ctrl+X", "k").Do(func() {
		killEditorBuffer(editor)
	})

	// Mark list
	// (the keys below are in markListUsage)
	km.Bind("Alt+u").Do(func() {
		mks := editor.FilterByCharacters("")
		if len(mks) == 0 {
			gecore.Echo.AddText("The mark is not set now")
			return
		}

		// Minibuffer
		mb := editorleaf.MinibufferManager()
		// Popupmenu
		pm := manager.NewPopupmenuManager()

		close := func() {
			pm.Close()
			mb.Close()
		}

		// PathScope of this Mark mode only (see listScope): "|all",
		// "|workspaces" and "|current" in the filter input change it.
		scope := newListScope(pathscope.FeatureMark, mb)

		// The text at each mark is read again at every update, so the list
		// shows what is there now and not the label of the time the mark was set.
		texts := editorleaf.NewMarkTextCache()

		updateItems := func() []string {
			filter, typingCommand := scope.input()
			texts.Begin()
			rows := map[*mark.Mark]markRow{}
			// All the marks of the scope (no text filter there: textOf
			// collects the rows), then narrowed and ordered here by
			// markRow.matchRank: the text at the mark, the file, the
			// workspace and the line number are matched. The newest first
			// among the same rank.
			inScopeMarks, inScope, total := editor.FilterMarksWith("", scope.Matcher(), func(mk *mark.Mark) string {
				rows[mk] = newMarkRow(mk, texts)
				return ""
			})
			labelMarkWorkspaces(inScopeMarks, rows)
			mks = mks[:0]
			for _, i := range utils.RankIndexes(len(inScopeMarks), 0, func(i int) int {
				return rows[inScopeMarks[i]].matchRank(filter)
			}) {
				mks = append(mks, inScopeMarks[i])
			}
			items := formatMarkItems(mks, rows, popupTextWidth())
			pm.SetItems(items)
			scope.showStatus(inScope, total, typingCommand)
			return items
		}

		getMarkByMarksIndex := func() *mark.Mark {
			index, _ := pm.GetItem()
			if index < 0 || index >= len(mks) {
				gecore.Echo.AddText(fmt.Sprintf("Out of index: %d, %v", index, mks)).WithStyle(theme.ColorEchoRed)
				return nil
			}
			return mks[index]
		}

		resolveMark := func(mk *mark.Mark) *mark.Mark {
			if mk == nil {
				return nil
			}
			_, err := os.Stat(mk.FilePath)
			if os.IsNotExist(err) && editorleaf.BufferSets.Contains(mk.FilePath) {
				// A file that is open but not saved yet has no file on disk.
				return mk
			}
			if err != nil {
				marks.Marks.Remove(mk)
				updateItems()

				if os.IsNotExist(err) {
					gecore.Echo.AddText(
						fmt.Sprintf("Mark file not found: %s", mk.FilePath),
					).WithStyle(theme.ColorEchoRed)
				} else {
					gecore.Echo.AddText(
						fmt.Sprintf("Cannot access mark file %s: %v", mk.FilePath, err),
					).WithStyle(theme.ColorEchoRed)
				}
				return nil
			}
			return mk
		}

		bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
			km.Bind("Tab").Do(func() {
				if !scope.tab() {
					mb.Editor().InsertTab()
				}
			})
			// Delete and Ctrl+D remove the selected mark; with no mark
			// listed they delete a character of the filter as usual.
			removeMark := func() {
				mk := getMarkByMarksIndex()
				if mk == nil {
					mb.Editor().DeleteRune()
					return
				}
				index, _ := pm.GetItem()
				marks.Marks.Remove(mk)
				updateItems()
				// The rows may be formatted again (the widths of the
				// columns change): keep the selection at its place.
				if p := pm.Popupmenu(); p != nil {
					p.SetItems(p.Items(), index)
				}
			}
			km.Bind("Delete").Do(removeMark)
			km.Bind("Ctrl+D").Do(removeMark)
			km.Bind("Enter").Do(func() {
				if scope.apply() {
					return
				}
				mk := resolveMark(getMarkByMarksIndex())
				if mk == nil {
					return
				}
				if err := editor.OpenMarkPositionInCurrentBuffer(mk); err != nil {
					gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
				}
				close()
			})
			km.Bind("Alt+Enter").Do(func() {
				if scope.apply() {
					return
				}
				mk := resolveMark(getMarkByMarksIndex())
				if mk == nil {
					return
				}
				if err := editor.OpenMarkPosition(mk); err != nil {
					gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
				}
				close()
			})
		}

		// Leave bindPmKeymap nil here instead of binding it;
		// it is bound in the minibuffer's keymap
		pmSession := popupmenu.NewSession([]string{}, nil)
		pm.Start(pmSession)

		// Minibuffer
		if !mb.IsActive() {
			mbSession := editorleaf.NewSession("Filter: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
				pm.SetItems(updateItems()) // here, need first layout drawing.

				KeysetMinibufferCommon(km, miniEditor)
				bindPmKeymap(km, pm)
			})
			mbSession.Usage = markListUsage()
			mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
				updateItems()
			})
			// The minibuffer is active only now: show the state in the echo line.
			updateItems()
		}
	})

	// Buffer list
	// C-x C-b : Switch buffer in the active leaf
	//
	// The open buffers come first (the most recently used first), then the
	// closed buffers of the workspace of this pane: the files that were open
	// but not shown when the workspace was left (editorleaf/
	// workspace_closed_buffers.go), the most recently used first. Enter
	// switches to an open buffer and opens a closed one again; Delete and
	// C-d close an open buffer (after a y/n) and remove a closed one from the
	// list.
	km.Bind("Ctrl+X", "Ctrl+b").Do(func() {
		// Minibuffer
		mb := editorleaf.MinibufferManager()
		// Popupmenu
		pm := manager.NewPopupmenuManager()

		close := func() {
			mb.Close()
			pm.Close()
		}

		// The rows shown: the open buffers, then the closed ones.
		var openRows buffer.BufferSets
		var closedRows []string

		updateItems := func(filter string) []string {
			// The most recently used first (the order of BufferSets); the
			// text is matched as in Alt+p: with the name of the file, and
			// "dir/name" with the directories just above it (see
			// quickOpenMatchRank). The better matches first, the open
			// buffers before the closed ones. Only the buffers of the
			// workspace of this pane are listed (BufferSetsOf).
			all := editorleaf.BufferSetsOf(editor)
			openRows = buffer.BufferSets{}
			for _, i := range utils.RankIndexes(len(all), 0, func(i int) int {
				name := all[i].GetPath()
				if name == "" || !filepath.IsAbs(name) {
					name = all[i].GetBase() // not a file (a scratch buffer)
				}
				return quickOpenMatchRank(name, filter)
			}) {
				openRows = append(openRows, all[i])
			}
			closed := editorleaf.ClosedBuffersOf(editor)
			closedRows = closedRows[:0]
			for _, i := range utils.RankIndexes(len(closed), 0, func(i int) int {
				return quickOpenMatchRank(closed[i], filter)
			}) {
				closedRows = append(closedRows, closed[i])
			}
			if mb.IsActive() {
				gecore.Echo.SetUsage(bufferListUsage(len(openRows), len(closedRows))...)
			}
			if len(openRows) == 1 && len(closedRows) == 0 {
				if utils.IsSameFile(openRows[0].GetPath(), filter) {
					return []string{}
				}
			}
			// Same layout as recent-open: "file name  directory".
			// Each row starts with the state of the buffer, as in the mode
			// line; a closed buffer has a blank second character.
			n := len(openRows) + len(closedRows)
			names := make([]string, 0, n)
			dirs := make([]string, 0, n)
			marks := make([]string, 0, n)
			for _, buff := range openRows {
				names = append(names, buff.EditBuffer.GetBase())
				dir := ""
				if path := buff.EditBuffer.GetPath(); path != "" {
					dir = filepath.Dir(path)
				}
				dirs = append(dirs, dir)
				marks = append(marks, buff.EditBuffer.StateMark())
			}
			for _, path := range closedRows {
				names = append(names, filepath.Base(path))
				dirs = append(dirs, filepath.Dir(path))
				marks = append(marks, editorleaf.ClosedBufferStateMark(editor, path))
			}
			return withStateMarks(marks, nameDirLines(names, dirs, popupTextWidth()-stateMarkWidth))
		}

		refresh := func() {
			bytes, _, _ := mb.GetBytes()
			pm.SetItems(updateItems(string(bytes)))
		}

		// removeClosed takes a closed buffer out of the list; the list stays
		// open.
		removeClosed := func(path string, why string) {
			if err := editorleaf.RemoveClosedBuffer(editor, path); err != nil {
				gelog.Error("closed buffers: save", "err", err)
				gecore.Echo.AddText("Cannot save the list of closed buffers: " + err.Error()).WithStyle(theme.ColorEchoRed)
			} else if why != "" {
				gecore.Echo.AddText(why).WithStyle(theme.ColorEchoYellow)
			}
			refresh()
		}

		bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
			km.Bind("Enter").Do(func() {
				index, _ := pm.GetItem()
				switch {
				case index >= 0 && index < len(openRows):
					// By the buffer, not by its path: every workspace has an
					// "unnamed" of its own, and a path finds the first one.
					editor.SwitchToBuffer(openRows[index].EditBuffer)
					close()
				case index >= len(openRows) && index < len(openRows)+len(closedRows):
					path := closedRows[index-len(openRows)]
					if _, err := os.Stat(path); err != nil {
						// A file that is gone is removed from the list,
						// which stays open so that another row can be chosen.
						removeClosed(path, fmt.Sprintf("File not found, removed from the list: %s", path))
						return
					}
					close()
					if _, err := editor.OpenFile(path); err != nil {
						gecore.Echo.AddText(err.Error()).WithStyle(theme.ColorEchoRed)
					}
				default:
					gelog.Error("Out of buffer index", "index", index, "open", len(openRows), "closed", len(closedRows))
				}
			})

			// Delete and C-d: close the selected open buffer (after a y/n),
			// or remove the selected closed buffer from the list. With
			// nothing listed they delete a character of the filter as usual.
			deleteRow := func() {
				index, _ := pm.GetItem()
				switch {
				case index >= 0 && index < len(openRows):
					bs := openRows[index]
					eb := bs.EditBuffer
					close()
					prompt := fmt.Sprintf("Kill buffer %s? ", eb.GetBase())
					editorleaf.AskAnswer(prompt, editorleaf.YesNo, func(a locale.Answer) {
						if a != locale.AnswerYes {
							return
						}
						// C-x k on it: it is shown here first, so that a
						// modified buffer is asked about as usual, and the
						// pane goes back to the buffer it showed before.
						editor.SwitchToBuffer(eb)
						killEditorBuffer(editor)
					})
				case index >= len(openRows) && index < len(openRows)+len(closedRows):
					removeClosed(closedRows[index-len(openRows)], "")
				default:
					mb.Editor().DeleteRune()
				}
			}
			km.Bind("Delete").Do(deleteRow)
			km.Bind("Ctrl+D").Do(deleteRow)
		}

		// Leave bindPmKeymap nil here instead of binding it;
		// it is bound in the minibuffer's keymap
		pmSession := popupmenu.NewSession([]string{}, nil)
		pm.Start(pmSession)

		if !mb.IsActive() {
			mbSession := editorleaf.NewSession("Switch buffer to: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
				bytes, _, _ := mb.GetBytes()
				text := string(bytes)
				pm.SetItems(updateItems(text)) // here, need first layout drawing.

				KeysetMinibufferCommon(km, miniEditor)
				bindPmKeymap(km, pm)
			})
			mbSession.Usage = bufferListUsage(-1, -1)
			mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
				refresh()
			})

			mb.SetBytes([]byte{}) // Clear minibuffer content
			// The minibuffer is active only now: show the counts in the echo line.
			refresh()
		}
	})

	// Save as
	km.Bind("Ctrl+X", "Ctrl+w").Do(func() {
		const (
			InputMinibuffer utils.TargetValue = iota
			InputYesNo
		)
		state := utils.NewToggleTarget(InputMinibuffer, InputYesNo)

		currentPath := editor.GetPath()
		newPath := ""
		mb := editorleaf.MinibufferManager()
		if mb.IsActive() {
			return
		}

		mbSession := editorleaf.NewSession("File to save in: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
			// Map the default keys first
			KeysetMinibufferCommon(km, miniEditor)

			// Map the keys specific to this session
			km.Bind("Enter").Do(func() {
				state.IfActive(InputMinibuffer, func() {
					bytes, _, _ := mb.GetBytes()
					newPath = string(bytes) // read by the y/n below
					if utils.IsSameFile(currentPath, newPath) {
						mb.Close()
						return
					}
					if !utils.ExistsFile(newPath) {
						// Closed first: the save may ask (an unusual
						// name), in the minibuffer.
						mb.Close()
						editor.ChangeFilePath(newPath)
						editor.SaveFile()
						return
					}
					mb.SetString(newPath + "\n" + editorleaf.AnswerPrompt("The file already exists. Do you want to overwrite it? ", editorleaf.YesNo))
					miniEditor.MoveCursorEndOfFile()
					state.SetCurrent(InputYesNo)
				})
			})
			km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
				result := keychord.DispatchNotFound
				state.IfActive(InputYesNo, func() {
					result = keychord.DispatchExecuted
					switch locale.Current().Answer(ev.Str()) {
					case locale.AnswerYes:
						mb.Close() // see above
						editor.ChangeFilePath(newPath)
						editor.SaveFile()
						return
					case locale.AnswerNo:
						mb.SetString(newPath)
						miniEditor.MoveCursorEndOfFile()
						state.SetCurrent(InputMinibuffer)
						return
					}
				})
				return "", result
			})
		})

		mb.Start(mbSession, nil)
		mb.SetString(currentPath) // Initial minibuffer content
		mb.Editor().MoveCursorEndOfFile()
	})

	// Rough guidelines for the display:
	//
	// 1. Length of a code file name
	// - about 8 to 15 characters (including the extension)
	//
	// 2. Length of a code file's parent directory name
	// - about 4 to 12 characters
	//
	// 3. Number of lines of code (per file)
	// - about 40 to 300 lines
	//
	// 4. Label
	// -

	// --------------------------------------------------
	// Open file / Find file
	km.Bind("Ctrl+X", "Ctrl+F").Do(func() {
		const (
			// Prepared for toggling focus, but not needed
			// InputMinibuffer utils.TargetValue = iota
			// InputPopupmenu

			SEP = string(filepath.Separator) // OK in 1.25+
		)

		mb := editorleaf.MinibufferManager()
		pm := manager.NewPopupmenuManager()

		var buffers []utils.FileEvent
		items := []string{}

		close := func() {
			mb.Close()
			pm.Close()
		}

		// openFile opens the path as it is typed. When the file is opened (a
		// new file is too), its directory is where the next Find file of this
		// workspace starts; C-g does not get here. The ".." of the path are
		// those of the file system, as the directories were listed
		// ("link/../x" is x next to what link points to; physicalPath).
		openFile := func(path string) {
			fsPath := physicalPath(expandTilde(path))
			if _, err := editor.OpenFile(fsPath); err == nil {
				rememberFindFileDir(fsPath)
			}
		}

		updateItems := func(filter string) {
			items = []string{}

			var names []string
			for _, buff := range buffers {
				item := filepath.Base(buff.Path)
				if buff.IsDir {
					item += SEP
				}
				names = append(names, item)
			}
			// The names are matched as in Alt+p (the name of a file, see
			// quickOpenMatchRank): "mf" finds mark_format.go, and the
			// characters only scattered in a name do not match. The better
			// matches come first; the order of the directory among them.
			for _, i := range utils.RankIndexes(len(names), 0, func(i int) int {
				return quickOpenMatchRank(trimSeps(names[i]), filter)
			}) {
				items = append(items, names[i])
			}
			if len(items) == 1 {
				if trimSeps(items[0]) == filter {
					items = []string{}
				}
			}
			pm.Active(len(items) != 0)
			pm.SetItems(items)
		}

		updateBuffers := func(path string) {
			if path == "." {
				path += SEP
			}
			buffers = utils.Dirwalk2(path)
		}

		bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
			// KeysetPopupmenuCommon(km, pm.Popupmenu())
			// acceptCandidate uses the selected item of the popupmenu: a directory is
			// entered, a file is filled in. open: the file that is typed already is
			// opened (Enter); Tab only completes.
			acceptCandidate := func(open bool) {
				index, _ := pm.GetItem()
				base := items[index]

				bytes, _, _ := mb.GetBytes()
				current := string(bytes) // May be incomplete input, so do not use it as is
				// The directory as it is typed, with its separator: it is not
				// cleaned, so "link/../" stays the directory that was listed
				// (filepath.Join would make "link/.." the directory that has
				// link). A name of the current directory that begins with "~"
				// is escaped, so that it is not taken for a home directory.
				dir, _ := filepath.Split(current)
				path := dir + base
				if dir == "" {
					path = escapeTildeName(base)
				}

				info, err := os.Stat(expandTilde(path))
				if errors.Is(err, os.ErrNotExist) {
					parent := trimSeps(dir)
					if parent == "" && dir != "" {
						parent = dir // the root
					}
					path := filepath.Join(filepath.Dir(parent), base)
					mb.SetString(path)
				} else if err != nil {
					gelog.Error(err.Error())
					gecore.Echo.AddText(err.Error())
				} else {
					if info.IsDir() {
						path := trimSeps(path) + SEP
						mb.SetString(path)
						mb.Editor().MoveCursorEndOfLine()
						updateBuffers(expandTilde(path))
						updateItems("")
					} else {
						if path == current {
							if !open {
								return // Tab only completes
							}
							// The selected file is what is typed already
							// (e.g. "Makefile" while "Makefile.ja_JP" is
							// also listed): open it. Filling it in again
							// changes nothing, so Enter would never open.
							gecore.Echo.AddText("open:" + path)
							openFile(path)
							close()
							return
						}
						buffers = []utils.FileEvent{}
						items = []string{}
						updateItems("")
						mb.SetString(path)
					}
				}
				mb.Editor().MoveCursorEndOfLine()
			}

			// openTyped opens the path as it is typed, whatever the popupmenu lists
			// (a new file when it does not exist).
			openTyped := func() {
				bytes, _, _ := mb.GetBytes()
				path := string(bytes)

				// "." and "dir/." are the directory itself: they become "./"
				// and "dir/" (not "dir/./"), and its entries are listed.
				if d, name := filepath.Split(path); name == "." {
					path = d
					if path == "" {
						path = "." + SEP
					}
				}

				// "~" is the home directory; the minibuffer keeps what was typed.
				info, err := os.Stat(expandTilde(path))
				if errors.Is(err, os.ErrNotExist) {
					gecore.Echo.AddText("New file: " + path)
					openFile(path)
					close()
					return
				} else if err != nil {
					gelog.Error(err.Error())
					gecore.Echo.AddText(err.Error())
					return
				}
				if info.IsDir() {
					path := trimSeps(path) + SEP
					mb.SetString(path)
					mb.Editor().MoveCursorEndOfLine()
					updateBuffers(expandTilde(path))
					updateItems("")
				} else {
					gecore.Echo.AddText("open:" + path)
					openFile(path)
					close()
				}
			}

			km.Bind("Enter").Do(func() {
				index, _ := pm.GetItem()
				if index == -1 {
					pm.Active(false)
				}
				if pm.IsActive() {
					acceptCandidate(true)
				} else {
					openTyped()
				}
			})
			// Alt+Enter opens what is typed, even when a candidate is listed (a new
			// "foo" while "foobar" exists).
			km.Bind("Alt+Enter").Do(openTyped)
			// Tab completes with the selected candidate.
			km.Bind("Tab").Do(func() {
				if index, _ := pm.GetItem(); index >= 0 && pm.IsActive() {
					acceptCandidate(false)
				}
			})
		}

		// Leave bindPmKeymap nil here instead of binding it;
		// it is bound in the minibuffer's keymap
		pmSession := popupmenu.NewSession([]string{}, nil)
		pm.Start(pmSession)

		if !mb.IsActive() {
			mbSession := editorleaf.NewSession("Find file: ", func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
				// here, need first layout drawing.
				updateBuffers("")
				updateItems("")

				KeysetMinibufferCommon(km, miniEditor)
				bindPmKeymap(km, pm)
			})
			// The list is rebuilt only when the text has changed. A key that
			// leaves the text as it is (Enter on the candidate that is typed
			// already, Tab on a file, cursor keys) must not
			// bring the popupmenu back.
			lastPath := ""
			mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
				bytes, _, _ := mb.GetBytes()
				path := string(bytes)
				if path == lastPath {
					return
				}
				lastPath = path

				// fsPath is the path of the file system ("~" is the home
				// directory, and `\~x` is the name "~x"); path, as typed,
				// is what the minibuffer shows and keeps. listDir is the
				// directory whose entries are listed, and name what is typed
				// in it (findFileListTarget): "." and ".." while they are
				// typed narrow the list (the hidden entries, "..data").
				fsPath := expandTilde(path)
				listDir, name := findFileListTarget(path)

				info, err := os.Stat(fsPath)
				if errors.Is(err, os.ErrNotExist) {
					updateBuffers(listDir)
					if name == "." {
						name = ""
					}
					updateItems(name)
					return
				} else if err != nil {
					gelog.Error(err.Error())
					gecore.Echo.AddText(err.Error())
					return
				}
				// A directory whose name is also the beginning of other
				// entries (".git/" and ".gitignore", "ge/" and "GE.md") is
				// listed with them, like a file: adding "/" would take the
				// others away. "." and "dir/." are never complete (".." is
				// always next to them); see hasSiblingWithPrefix.
				if info.IsDir() && !hasSiblingWithPrefix(listDir, name, info) {
					updateBuffers(fsPath)
					updateItems("")
					if result != keychord.DispatchExecuted {
						b := mb.Editor().IsEndOfLine()
						mb.SetString(trimSeps(path) + SEP)
						mb.Editor().MoveCursorEndOfLine()
						if b {
							mb.Editor().MoveCursorEndOfLine()
						}
					}
				} else {
					// A file: keep listing its directory, narrowed by the name
					// typed so far ("ge" also lists "ge.log"). Clearing the list
					// here made the popupmenu empty at "ge".
					updateBuffers(listDir)
					updateItems(name)
				}
			})
			// Initial value: the start directory (home as "~") plus a separator ("~/ge/").
			// The start directory is the directory of the file last opened with C-x C-f
			// in this workspace; otherwise the directory of the file being edited
			// (when it is on disk); otherwise the workspace's first directory;
			// otherwise the cwd (findFileStartDir).
			// A typed name is taken relative to it. Relative paths are handled as before.
			home, _ := userHomeDir()
			initialString := findFileInitial(currentFindFileStartDir(editor.GetPath()), home)
			lastPath = initialString
			mb.SetString(initialString)
			mb.Editor().MoveCursorEndOfLine()
			updateBuffers(expandTilde(initialString))
			updateItems("")
			pm.Active(true)
		}
	})
	// ------------------------------

}

// killEditorBuffer closes the buffer of editor, the active pane, as C-x k:
// a modified buffer is asked about first ("Save changes ... before closing?").
func killEditorBuffer(editor *editorleaf.Editorleaf) {
	killBuffer := func() {
		// Kill buffer in the active leaf and also same buffer leaf, keep windows
		// Window state remains the same
		// Close the displayed bufferSet
		// Therefore
		// Also close the same bufferSet opened in windows other than active
		leaf := tree.GetActiveTree().GetLeaf()
		leaf.Kill(leaf, true)
	}

	if editor.IsDirtyFlag() {
		// Minibuffer
		mb := editorleaf.MinibufferManager()
		if !mb.IsActive() {
			base := filepath.Base(editor.GetPath())
			prompt := fmt.Sprintf("Save changes to %s before closing? ", base)
			// The minibuffer is closed first (AskAnswer): a changed
			// file on disk is asked about in the minibuffer, and the
			// buffer is killed only after the answer.
			editorleaf.AskAnswer(prompt, editorleaf.YesNo, func(a locale.Answer) {
				switch a {
				case locale.AnswerYes:
					editor.SaveFileThen(killBuffer) // echo Wrote ...
				case locale.AnswerNo:
					killBuffer()
				}
			})
		}
	} else {
		killBuffer()
	}
}

// bufferListUsage is what the echo line shows while the buffer list (C-x C-b)
// is open: the numbers of open and closed buffers listed (not shown when
// negative), and the keys.
func bufferListUsage(open, closed int) []string {
	title := "Buffers"
	if open >= 0 && closed >= 0 {
		title = fmt.Sprintf("Buffers: %d open, %d closed", open, closed)
	}
	return []string{
		title,
		"Up/Down:select", "Enter:switch/reopen",
		"Delete/C-d:kill buffer/remove closed",
		"C-g:quit",
	}
}

// markListUsage is what the echo line shows while the mark list is open: the
// keys bound in the Alt+u handler.
func markListUsage() []string {
	return []string{
		"Mark",
		"Up/Down:select", "Enter:open here", "Alt-Enter:open in its workspace",
		"Delete/C-d:remove mark", "Tab:complete |scope",
		"C-g:quit",
	}
}
