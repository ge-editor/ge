package main

import (
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/screen"
)

// externalChangeMarker is the data of the EventInterrupt that the watcher
// posts when the file of the active editor was changed by another program.
const externalChangeMarker = "ge-file-changed"

// externalChangeInterval is how often the file of the active editor is
// looked at. One stat of one file.
const externalChangeInterval = 2 * time.Second

var externalWatcher struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// startExternalChangeWatcher starts a goroutine that looks at the file of
// the active editor every interval. The question "reload?" itself is asked on
// the main loop (see handleExternalChange), so the goroutine only wakes the
// loop up, and only when there is something to ask.
func startExternalChangeWatcher(interval time.Duration) {
	w := &externalWatcher
	w.stop = make(chan struct{})
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if externalChangeWaiting() {
					postExternalChange()
				}
			case <-w.stop:
				return
			}
		}
	}()
}

// stopExternalChangeWatcher stops the goroutine and waits for it.
func stopExternalChangeWatcher() {
	w := &externalWatcher
	w.once.Do(func() {
		if w.stop != nil {
			close(w.stop)
			<-w.done
		}
	})
}

// externalChangeWaiting reads the leaf state, so it runs with uiMu held.
func externalChangeWaiting() bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	return !modeManager.IsInMode() && editorleaf.ActiveFileChangedOnDisk()
}

func postExternalChange() {
	// EventQ is closed by Fini: a tick while ge quits must not panic.
	defer func() { _ = recover() }()
	select {
	case screen.Get().EventQ() <- tcell.NewEventInterrupt(externalChangeMarker):
	default: // the loop is busy; the next tick asks again
	}
}

// handleExternalChange runs on the main loop (event holds uiMu).
func handleExternalChange() {
	if modeManager.IsInMode() {
		return
	}
	editorleaf.CheckExternalChange()
}
