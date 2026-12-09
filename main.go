package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/graphics"
	"github.com/ge-editor/gecore/marks"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/theme"
)

var (
	Screen *screen.Screen
	quit   chan struct{} = make(chan struct{})
)

func main() {
	// "ge --version": print and exit, before the terminal is taken.
	if gecore.ShowVersion {
		fmt.Print(versionText())
		return
	}

	gelog.Debug("--- Start ge ---")

	// Ask the terminal about images before tcell takes it (tcell discards
	// the answers of the graphics protocol).
	graphics.Probe()

	Screen = screen.Get()
	defer func() {
		graphics.Shutdown() // delete the images given to the terminal
		Screen.Clear()
		Screen.Fini()
	}()
	if tty, ok := Screen.Tty(); ok {
		graphics.Setup(Screen.Colors(), tty)
	} else {
		graphics.Setup(Screen.Colors(), nil)
	}

	v := tree.LeafTypes.GetDefaultLeafType()
	tree.SetRootTree(tree.NewRootTree(v))
	tree.SetActiveTree(tree.GetRootTree())

	// The first workspace adopts the RootTree created above.
	initialWorkspace, err := workspace.InitDefault(gecore.WorkSpaces)
	if err != nil {
		gelog.Error(err.Error())
	}

	// Register Overlay Manager
	overlay.OverlayManager().SetTree(tree.CurrentRootOverlay{})
	overlay.OverlayManager().SetMinibuffer(editorleaf.MinibufferManager())
	overlay.OverlayManager().SetEcho(gecore.Echo)

	// Register Cancel Manager
	// gecore.CancelManager().Register(manager.MinibufferManager())

	// Register key dispatch pipeline layers (see key_dispatcher.go).
	// keyset.go の init() で macroMode が設定済みであることが前提のため、
	// (全 init() 完了後に実行される) main() の中で呼ぶ。
	initKeyLayers()

	gecore.InitQuitGuardManager(quit)
	// After the buffer guard (registered by the first editor leaf): ask for
	// the files of the workspaces that have none.
	gecore.QuitGuardManager.Register(newWorkspaceQuitGuard(), gecore.GuardWaitResolved)

	// "--work FILE" / "--default-work": load workspace files. Needs the
	// overlay registered above (loading lays out the screen) and the Echo.
	restoreWorkspaces(initialWorkspace)
	startWorkspaceAutoSave(workspace.DefaultAutoSaveInterval)
	startExternalChangeWatcher(externalChangeInterval)

	// The buffers of the command line were created before any workspace
	// existed: start their language servers now.
	lspAttachExistingBuffers()

	// Accept requests from ge-remote (see remote_server.go).
	if srv := startRemoteServer(); srv != nil {
		defer srv.Close()
	}

	// First echo
	gecore.Echo.AddText(ver())

	mainLoop()
}

var tcellEvent chan tcell.Event

// 描画要求。バッファ1で合流させる(何回要求されても保留は1つ)。
var drawReq = make(chan struct{}, 1)

// 最新の draw 用 ctx。drawLoop が描画開始時に読む。
type ctxBox struct{ ctx context.Context }

var latestDrawCtx atomic.Pointer[ctxBox]

// requestDraw は main goroutine(mainLoop)からのみ呼ぶ。
// 次の draw を1つだけ予約する。
func requestDraw() {
	select {
	case drawReq <- struct{}{}:
	default: // すでに保留中なら合流
	}
}

// newDrawCtx は、これから始まる draw の ctx を新しくする (前の世代は
// キャンセルされる)。uiMu を持った状態で、状態を変えた直後に呼ぶ。
//
// draw も uiMu を持って走るので、ここで止まる draw は無い。以前は
// requestDraw (uiMu の外) で Rotate していたため、イベント処理の直後に
// uiMu を取って「最新の状態を描いている」draw をキャンセルし、同じ内容を
// もう一度描き直すことがあった。
func newDrawCtx() {
	latestDrawCtx.Store(&ctxBox{tree.ECM.Rotate("draw")})
}

var uiMu sync.Mutex

// lastScreenW, lastScreenH: the size of the last EventResize (UI goroutine).
var lastScreenW, lastScreenH int

func eventLocked(tev tcell.Event) {
	uiMu.Lock()
	defer uiMu.Unlock()
	event(tev)
	newDrawCtx()
}

// drawLoop は描画専用の goroutine。draw は常にこの1本でしか走らない。
func drawLoop(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)

	for {
		select {
		case <-stop:
			return
		case <-drawReq:
		}

		uiMu.Lock()
		// ctx はロックを取ってから読む: 描くのは今の状態で、その状態を
		// 作ったイベントの ctx がこれ。
		box := latestDrawCtx.Load()
		if box == nil {
			uiMu.Unlock()
			continue
		}
		if !draw(box.ctx) {
			// The images of the frame are given to the terminal before
			// the cells that show them.
			graphics.FlushFrame()
			Screen.Show()
			// Restore the editor's default foreground and background colors
			// for IME preedit rendering. Only after Show, which is what
			// changes them: a canceled draw wrote nothing to the terminal,
			// and this is a write of its own (not buffered by tcell).
			theme.RestoreTerminalAttributes()
		}
		uiMu.Unlock()
	}
}

func mainLoop() {
	tcellEvent = Screen.EventQ()

	stop := make(chan struct{})
	done := make(chan struct{})
	go drawLoop(stop, done)

	// 終了時は実行中の draw をキャンセルし、drawLoop の終了を待ってから
	// main() の defer で Screen.Fini() が走るようにする。
	defer func() {
		close(stop)
		tree.ECM.Rotate("draw")
		<-done
	}()

	for tev := range tcellEvent {
		eventLocked(tev)
		if consumeMoreEvents() {
			break // quit ge-editor
		}
		requestDraw()
	}
}

func beforeQuit() {
	// Save every workspace one last time (after the quit guards were
	// resolved, so the layout is the final one).
	stopExternalChangeWatcher()
	stopWorkspaceAutoSave()

	// Stop the language servers (shutdown / exit), bounded in time.
	lspShutdownAll()

	// The files of the workspaces are final now (chosen in the quit guard and
	// written above): bring the marks up to date, then let them be written.
	syncMarksWithWorkspaces()

	if err := state.StateSave(); err != nil {
		gelog.Error(err.Error())
	}

	marks.Marks.StopAutoSave()
}

func consumeMoreEvents() bool {

	// Keep consuming events while they continue to arrive.
	// Return when no event arrives within the timeout.
	// timer := time.NewTimer(10 * time.Millisecond)
	// timer := time.NewTimer(16 * time.Millisecond)
	timer := time.NewTimer(8 * time.Millisecond)
	defer timer.Stop()

	for {
		select {
		case ev := <-tcellEvent:
			eventLocked(ev)
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(1 * time.Millisecond)

		case <-quit:
			beforeQuit()
			return true

		case <-timer.C:
			return false
		}
	}
}

// debug
// var drawCount int

func draw(ctx context.Context) bool {
	// The panes that did not change keep their cells (see screen.BeginFrame).
	screen.BeginFrame()
	// debug
	// gecore.Echo.AddText(fmt.Sprintf("draw %d", drawCount))
	// drawCount += 1

	if overlay.OverlayManager().Draw(ctx) {
		return true
	}

	if modeManager.IsInMode() {
		modeManager.CurrentMode().Draw(ctx)
	}

	return false
}

func event(tev tcell.Event) {
	// The message of the echo line stays until the user does something
	// (see gecore/echo.go). Before the pending updates: a message they add
	// has not been seen yet.
	if isUserInput(tev) {
		gecore.Echo.ClearShown()
	}

	// treesitter
	editorleaf.ApplyPendingSyntaxUpdates()

	/*
		gelog.Debug("EVENT",
			"type", fmt.Sprintf("%T", tev),
			"event", fmt.Sprintf("%v", tev),
		)
	*/

	switch ev := (tev).(type) {
	case *tcell.EventInterrupt:
		gelog.Debug("EventInterrupt")
		if marker, ok := ev.Data().(string); ok && marker == remoteMarker {
			handleRemoteJobs()
			return
		}
		// gecore.Echo.AddText("Interrupt")

		// treesitter debug
		if marker, ok := ev.Data().(string); ok && marker == externalChangeMarker {
			handleExternalChange()
			return
		}
		if marker, ok := ev.Data().(string); ok && marker == "ge-syntax-update" {
			// gelog.Debug("ge-syntax-update")
			// gecore.Echo.AddText("ge-syntax-update")
			return
		}

	case *tcell.EventResize:
		// A new size of the terminal: every pane draws itself again. The
		// resize events posted only to wake the loop (postSyntaxUpdateWake)
		// have the same size and do not.
		if w, h := ev.Size(); w != lastScreenW || h != lastScreenH {
			lastScreenW, lastScreenH = w, h
			screen.ForceRedraw()
		}
		overlay.OverlayManager().Resize(*ev)
		Screen.Resize(ev.Size())

	case *tcell.EventKey:
		dispatch(*ev)

	case *tcell.EventMouse:
		// The leaf under the pointer gets the event (the explorer opens a
		// file on a click and scrolls with the wheel).
		tree.DispatchMouse(*ev)

		btn := ev.Buttons()
		if btn&tcell.WheelDown != 0 {
			// x, y := ev.Position()
			// _, y := ev.Position()
			// gelog.Debug("Mouse", "y", y)
			// マウスホイール下回転処理
			// -> 画面の表示開始行（ScrollTop）を +1〜3 行動かす
			// x, y := ev.Position() を使ってマウスカーソル下の要素だけスクロールさせることも可能
		}

	default:
	}
}

// isUserInput tells whether tev is an input of the user: a key (a paste
// comes as keys too), or a mouse button or wheel. A motion of the mouse without a button, a resize
// and the events posted by ge itself (to wake the loop) are not.
func isUserInput(tev tcell.Event) bool {
	switch ev := tev.(type) {
	case *tcell.EventKey:
		return true
	case *tcell.EventMouse:
		return ev.Buttons() != tcell.ButtonNone
	}
	return false
}
