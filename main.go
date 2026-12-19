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

	// Register key dispatch pipeline layers (see key_dispatcher.go).
	// This relies on macroMode having been set by init() in keyset.go, so it is
	// called from main() (which runs after every init() has completed).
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

// Draw requests. Buffered with size 1 so requests coalesce (at most one is pending however many are made).
var drawReq = make(chan struct{}, 1)

// The ctx for the latest draw. drawLoop reads it when a draw starts.
type ctxBox struct{ ctx context.Context }

var latestDrawCtx atomic.Pointer[ctxBox]

// requestDraw must be called only from the main goroutine (mainLoop).
// It schedules exactly one next draw.
func requestDraw() {
	select {
	case drawReq <- struct{}{}:
	default: // Coalesce if a request is already pending
	}
}

// newDrawCtx renews the ctx for the upcoming draw (the previous generation
// is canceled). Call it while holding uiMu, right after changing the state.
//
// Draws also run while holding uiMu, so no draw is stopped here. Previously
// the Rotate happened in requestDraw (outside uiMu), so a draw that had taken
// uiMu right after event handling and was drawing the latest state could be
// canceled and the same content drawn again.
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

// drawLoop is the goroutine dedicated to drawing. Draws only ever run on this one goroutine.
func drawLoop(stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)

	for {
		select {
		case <-stop:
			return
		case <-drawReq:
		}

		uiMu.Lock()
		// Read the ctx after taking the lock: what is drawn is the current state,
		// and this is the ctx of the event that produced that state.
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

	// On exit, cancel the running draw and wait for drawLoop to finish, so that
	// Screen.Fini() runs in main()'s defer only after that.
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

	// The buffers that are open but not shown, kept for the buffer list
	// (C-x C-b) of the next session. The panes are still there; they are
	// read with uiMu held, as the workspace save does.
	uiMu.Lock()
	err := editorleaf.SaveClosedBuffers()
	uiMu.Unlock()
	if err != nil {
		gelog.Error("closed buffers: save", "err", err)
	}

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

func draw(ctx context.Context) bool {
	// The panes that did not change keep their cells (see screen.BeginFrame).
	screen.BeginFrame()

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

	switch ev := (tev).(type) {
	case *tcell.EventInterrupt:
		if marker, ok := ev.Data().(string); ok && marker == remoteMarker {
			handleRemoteJobs()
			return
		}

		// treesitter debug
		if marker, ok := ev.Data().(string); ok && marker == externalChangeMarker {
			handleExternalChange()
			return
		}
		if marker, ok := ev.Data().(string); ok && marker == "ge-syntax-update" {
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

	default:
	}
}

// isUserInput tells whether tev is an input of the user: a key (a paste
// comes as keys too). A resize and the events posted by ge itself (to wake
// the loop) are not.
func isUserInput(tev tcell.Event) bool {
	_, ok := tev.(*tcell.EventKey)
	return ok
}
