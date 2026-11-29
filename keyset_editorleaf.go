package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

func KeysetEditorleaf(km *keychord.RootNode, editor *editorleaf.Editorleaf) {
	KeysetEditorleafCommon(km, editor)

	km.Bind("Enter").Do(editor.Autoindent)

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

	// 下記の様に UI の import が必要とされる設計は禁止
	// import
	// Session (gecore.Session) からは UI の状態を見てはいけない
	km.Bind("Ctrl+S").Do(func() {
		startSearch(editor)
	})
	km.Bind("Ctrl+R").Do(func() {
		startSearch(editor)
	})

	km.Bind("Ctrl+X", "k").Do(func() {
		// gecore.Echo.AddText("killBuffer buffer")
		killBuffer := func() {
			// Kill buffer in the active leaf and also same buffer leaf, keep windows
			// Window state remains the same
			// Close the displayed bufferSet
			// Therefore
			// Also close the same bufferSet opened in windows other than active
			leaf := tree.GetActiveTree().GetLeaf()
			leaf.Kill(leaf, true)
			// activeTree.Kill(leaf, true)
			// tree.GetRootTree().Kill(leaf, false)
		}

		if editor.IsDirtyFlag() {
			// Minibuffer
			mb := editorleaf.MinibufferManager()
			if !mb.IsActive() {
				base := filepath.Base(editor.GetPath())
				prompt := fmt.Sprintf("Save changes to %s before closing? [y/n]: ", base)
				mbSession := editorleaf.NewSession(prompt, func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
					km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
						switch ev.Str() {
						case "y", "Y":
							// Close first: a changed file on disk is asked
							// about in the minibuffer, and the buffer is
							// killed only after the answer.
							mb.Close()
							editor.SaveFileThen(killBuffer) // echo Wrote ...
						case "n", "N":
							killBuffer()
							mb.Close()
						}
						return "", keychord.DispatchExecuted
					})
				})
				mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {})
			}
		} else {
			killBuffer()
		}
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

		// PathScope of this Mark mode only. It starts from the setting of the
		// workspace, is changed by "|all", "|workspaces" and "|current" in the
		// filter input, and is dropped when the mode closes.
		var scope *pathscope.Session
		if w := workspace.Current(); w != nil {
			scope = w.NewSession(pathscope.FeatureMark)
		} else {
			scope = pathscope.NewSession(pathscope.All, nil)
		}
		// notice is the error of a scope command, shown once in the echo line.
		notice := ""

		// The text at each mark is read again at every update, so the list
		// shows what is there now and not the label of the time the mark was set.
		texts := editorleaf.NewMarkTextCache()

		updateItems := func() []string {
			bytes, _, _ := mb.GetBytes()
			filter, _, typingCommand := parseMarkInput(string(bytes))
			texts.Begin()
			rows := map[*mark.Mark]markRow{}
			var inScope, total int
			mks, inScope, total = editor.FilterMarksWith(filter, scope.Matcher(), func(mk *mark.Mark) string {
				r := newMarkRow(mk, texts)
				rows[mk] = r
				return r.filterText()
			})
			items := formatMarkItems(mks, rows, popupTextWidth())
			pm.SetItems(items)
			// The state of the Mark mode is shown in the echo line. The echo
			// text is cleared when it is drawn, so it is set again on every
			// update. It is not set once the mode is closed (this also runs
			// after the key that closed it).
			if mb.IsActive() {
				gecore.Echo.SetText(markScopeStatus(scope.Kind(), inScope, total, typingCommand))
				if notice != "" {
					gecore.Echo.AddText("⚠" + notice).WithStyle(theme.ColorEchoRed)
					notice = ""
				}
			}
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

		// applyScopeInput runs the input as a scope command when it starts with
		// "|". It reports whether it did, so that Enter does not open a mark.
		// The list and the echo line are rebuilt by updateItems, which runs
		// after every key.
		applyScopeInput := func() bool {
			bytes, _, _ := mb.GetBytes()
			_, name, isCommand := parseMarkInput(string(bytes))
			if !isCommand {
				return false
			}
			name = strings.TrimSpace(name)
			if name == "" {
				return true // "|" alone only shows the candidates in the echo line
			}
			kind, err := pathscope.ParseKind(name)
			if err != nil {
				notice = err.Error() // the input stays as typed
				return true
			}
			scope.Set(kind)
			mb.SetStringAtEnd("") // the text filter starts again from empty
			return true
		}

		bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
			// KeysetPopupmenuCommon(km, pm.Popupmenu())
			km.Bind("Tab").Do(func() {
				bytes, _, _ := mb.GetBytes()
				if completed, ok := completeMarkScopeInput(string(bytes)); ok {
					mb.SetStringAtEnd(completed)
					return
				}
				if _, _, typingCommand := parseMarkInput(string(bytes)); typingCommand {
					return // no tab character inside a scope command
				}
				mb.Editor().InsertTab()
			})
			// Delete and Ctrl+D remove the selected mark; with no mark
			// listed they delete a character of the filter as usual.
			removeMark := func() {
				mk := getMarkByMarksIndex()
				if mk == nil {
					mb.Editor().DeleteRune()
					return
				}
				marks.Marks.Remove(mk)
				updateItems()
			}
			km.Bind("Delete").Do(removeMark)
			km.Bind("Ctrl+D").Do(removeMark)
			km.Bind("Enter").Do(func() {
				if applyScopeInput() {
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
				if applyScopeInput() {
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

		// ここでは bindPmKeymap は bind せずに nil にしておく
		// miniBuffer のキーマップの中で bind する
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
	km.Bind("Ctrl+X", "Ctrl+b").Do(func() {
		// Minibuffer
		mb := editorleaf.MinibufferManager()
		// Popupmenu
		pm := manager.NewPopupmenuManager()

		close := func() {
			mb.Close()
			pm.Close()
		}

		var buffers *buffer.BufferSets

		updateItems := func(filter string) []string {
			// buffers = editor.GetBuffers() // All
			buffers = editor.GetBuffersFilterByCharacters(filter)
			if len(*buffers) == 1 {
				if utils.IsSameFile((*buffers)[0].GetPath(), filter) {
					return []string{}
				}
			}
			// Same layout as recent-open: "file name  directory".
			names := make([]string, 0, len(*buffers))
			dirs := make([]string, 0, len(*buffers))
			for _, buff := range *buffers {
				names = append(names, buff.EditBuffer.GetBase())
				dir := ""
				if path := buff.EditBuffer.GetPath(); path != "" {
					dir = filepath.Dir(path)
				}
				dirs = append(dirs, dir)
			}
			return nameDirLines(names, dirs, popupTextWidth())
		}

		bindPmKeymap := func(km *keychord.RootNode, pm *manager.PopupmenuManagerStruct) {
			// KeysetPopupmenuCommon(km, pm.Popupmenu())
			km.Bind("Enter").Do(func() {
				index, _ := pm.GetItem()
				if index < 0 || index >= len(*buffers) {
					gelog.Error("Out of buffer index", "index", index, "buffers", buffers)
					return
				}
				path := (*buffers)[index].GetPath()
				editor.OpenFile(path)
				close()
			})
		}

		// ここでは bindPmKeymap は bind せずに nil にしておく
		// miniBuffer のキーマップの中で bind する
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
			mb.Start(mbSession, func(result keychord.KeyDispatchTransition) {
				bytes, _, _ := mb.GetBytes()
				text := string(bytes)
				pm.SetItems(updateItems(text))
			})

			mb.SetBytes([]byte{}) // Clear minibuffer content
		}
	})

	// Save as
	// これはひとまず OK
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
			// 最初にデフォルトキーをマッピングする
			KeysetMinibufferCommon(km, miniEditor)

			// このセッション専用のキーをマッピングする
			km.Bind("Enter").Do(func() {
				state.IfActive(InputMinibuffer, func() {
					bytes, _, _ := mb.GetBytes()
					newPath := string(bytes)
					if utils.IsSameFile(currentPath, newPath) {
						mb.Close()
						return
					}
					if !utils.ExistsFile(newPath) {
						editor.ChangeFilePath(newPath)
						editor.SaveFile()
						mb.Close()
						return
					}
					mb.SetString(newPath + "\nThe file already exists. Do you want to overwrite it? [y/n]: ")
					miniEditor.MoveCursorEndOfFile()
					state.SetCurrent(InputYesNo)
				})
			})
			km.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
				result := keychord.DispatchNotFound
				state.IfActive(InputYesNo, func() {
					result = keychord.DispatchExecuted
					switch ev.Str() {
					case "y", "Y":
						editor.ChangeFilePath(newPath)
						editor.SaveFile()
						mb.Close()
						return
					case "n", "N":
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

	// 表示の際の目安はこのあたりにしようと思う:
	//
	// 1. コードファイルのファイル名の長さ
	// - 8〜15文字 程度（拡張子込み）
	//
	// 2. コードファイルの親ディレクトリー名の長さ
	// - 4〜12文字 程度
	//
	// 3. コードの行数（1ファイルあたり）
	// - 40〜300行 程度
	//
	// 4. Label
	// -

	// --------------------------------------------------
	// Open file / Find file
	// シンボリックリンクの先がディレクトリーの場合 / 異常
	km.Bind("Ctrl+X", "Ctrl+F").Do(func() {
		const (
			// Toggle focus 用に用意したが不要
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
		// workspace starts; C-g does not get here.
		openFile := func(path string) {
			fsPath := expandTilde(path)
			if _, err := editor.OpenFile(fsPath); err == nil {
				rememberFindFileDir(fsPath)
			}
		}

		updateItems := func(filter string) {
			items = []string{}

			for _, buff := range buffers {
				item := filepath.Base(buff.Path)
				if buff.IsDir && buff.Path != "." {
					item += SEP
				}
				if filter != "" && !utils.ContainsOrderedAllCharacters(item, filter) {
					continue
				}
				items = append(items, item)
			}
			if len(items) == 1 {
				if strings.TrimRight(items[0], SEP) == filter {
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
				path := ""
				dir := ""

				index, _ := pm.GetItem()
				base := items[index]

				bytes, _, _ := mb.GetBytes()
				current := string(bytes) // 入力途中の場合があるのでそのまま使用してはいけない
				dir = filepath.Dir(current)
				if dir == "." /* || dir == "" */ {
					dir = ""
					path = base
				} else {
					path = filepath.Join(dir, base)
				}

				info, err := os.Stat(expandTilde(path))
				if errors.Is(err, os.ErrNotExist) {
					path := filepath.Join(filepath.Dir(dir), base)
					mb.SetString(path)
				} else if err != nil {
					gelog.Error(err.Error())
					gecore.Echo.AddText(err.Error())
				} else {
					if info.IsDir() {
						path := strings.TrimRight(path, SEP) + SEP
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

				// FIX: "." はファイルとして開かず、"./" に展開して候補を出す
				if path == "." {
					path = "." + SEP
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
				if info.IsDir() { // FIX: path != "." 条件を削除
					path := strings.TrimRight(path, SEP) + SEP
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

		// ここでは bindPmKeymap は bind せずに nil にしておく
		// miniBuffer のキーマップの中で bind する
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

				// FIX: "." 入力中はカレントディレクトリーの項目を "." で絞り込む
				// (.gitignore などの隠しファイルを探すケース)
				if path == "." {
					updateBuffers(".")
					updateItems(".")
					return
				}

				// fsPath is the path of the file system ("~" is the home
				// directory, and `\~x` is the name "~x"); path, as typed,
				// is what the minibuffer shows and keeps.
				fsPath := expandTilde(path)

				info, err := os.Stat(fsPath)
				if errors.Is(err, os.ErrNotExist) {
					updateBuffers(filepath.Dir(fsPath))
					base := filepath.Base(fsPath)
					if base == "." {
						base = ""
					}
					updateItems(base)
					return
				} else if err != nil {
					gelog.Error(err.Error())
					gecore.Echo.AddText(err.Error())
					return
				}
				// A directory whose name is also the beginning of other
				// entries (".git/" and ".gitignore") is listed with them,
				// like a file: adding "/" would take the others away.
				//
				// "." and "dir/." are such names too (".git/" and
				// ".gitignore"; "./" is not the only thing they can be), so no
				// "/" is added while the directory has other hidden entries.
				if info.IsDir() && !hasSiblingWithPrefix(fsPath) { // FIX: path != "." 条件を削除 (上で処理済み)
					updateBuffers(fsPath)
					updateItems("")
					if result != keychord.DispatchExecuted {
						b := mb.Editor().IsEndOfLine()
						mb.SetString(strings.TrimRight(path, SEP) + SEP)
						mb.Editor().MoveCursorEndOfLine()
						if b {
							mb.Editor().MoveCursorEndOfLine()
						}
					}
				} else {
					// buffers = []utils.FileEvent{}
					// items = []string{}
					// updateItems("")

					// A file: keep listing its directory, narrowed by the name
					// typed so far ("ge" also lists "ge.log"). Clearing the list
					// here made the popupmenu empty at "ge".
					updateBuffers(filepath.Dir(fsPath))
					updateItems(filepath.Base(fsPath))
				}
			})
			// 初期値: 開始ディレクトリー (home は "~") と区切り文字 ("~/ge/")。
			// 開始ディレクトリーは、このワークスペースで最後に C-x C-f で開いた
			// ファイルのディレクトリー、なければ編集中のファイルのディレクトリー
			// (ディスク上にあるとき)、なければワークスペースの先頭のディレクトリー、
			// なければ cwd (findFileStartDir)。
			// 入力した名前はその下の名前になる。相対パスの扱いは今までと同じ。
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
