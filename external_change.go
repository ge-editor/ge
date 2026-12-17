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
// the active editor every interval (and whether the files of the buffers
// are still on disk, for the mark of the mode line). The question "reload?" itself is asked on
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
				if refreshDeletedFiles() || externalChangeWaiting() {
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

// refreshDeletedFiles looks whether the files of the buffers are still on
// disk, and reports whether a mode line has to be drawn again (the loop
// draws after the event that postExternalChange sends). It changes the
// state of the buffers, so that part runs with uiMu held; the stats do not.
func refreshDeletedFiles() bool {
	uiMu.Lock()
	probes := editorleaf.DeletionProbes()
	uiMu.Unlock()

	// The stats without the lock: on a slow file system (sshfs, NFS) they
	// would hold the keys and the draws.
	probes.Stat()

	uiMu.Lock()
	defer uiMu.Unlock()
	return probes.Apply()
}

// externalChangeWaiting reads the leaf state, so it runs with uiMu held.
func externalChangeWaiting() bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	return !modeManager.IsInMode() && editorleaf.ActiveFileChangedOnDisk()
}

func postExternalChange() {
	// Dropped when the loop is busy (the next tick asks again), while the
	// terminal is given away and while ge quits.
	screen.Get().Post(tcell.NewEventInterrupt(externalChangeMarker))
}

// handleExternalChange runs on the main loop (event holds uiMu).
func handleExternalChange() {
	if modeManager.IsInMode() {
		return
	}
	editorleaf.CheckExternalChange()
}
