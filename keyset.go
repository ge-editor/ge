package main

import (
	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/mode"
	"github.com/ge-editor/gecore/modes"
	"github.com/ge-editor/gecore/overlay"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/keychord"
)

// commandsForTree collects leaf commands from the focused leaf toward its
// parents, then appends global commands. Tree traversal belongs to the caller;
// excommand only resolves the ordered command list.
func commandsForTree(target *tree.Tree) []excommand.ExCommand {
	var commands []excommand.ExCommand
	for tr := target; tr != nil; tr = tr.Parent() {
		leaf := tr.GetLeaf()
		provider, ok := leaf.(excommand.CommandProvider)
		if ok {
			commands = append(commands, provider.Commands()...)
		}
	}
	return append(commands, excommand.GlobalCommands()...)
}

func init() {
	// Initialize keyboard macro
	// macroKey = keychord.NewRootNode()
	// macroModeManager = mode.NewManager(macroKey)
	macroMode = gecore.NewMacroMode(macroModeManager, func(km *keychord.RootNode, vm *gecore.MacroModeStruct) {
		km.Bind("e").Do(vm.Replay)
	}, dispatch)

	// Universal Cancel
	cancelKeyOnly.Bind("Ctrl+G").Do(func() {
		// gelog.Info("Universal Cancel")

		// Keyboard macro mode
		macroMode.AbortRecording()
		macroModeManager.CancelAll()

		// Modes
		// modeManager.Cancel()
		// modeManager.CancelAll()
		/* if modeManager.IsInMode() {
			modeManager.Cancel()
		} else {
			modeManager.CancelAll()
		} */
		if o, ok := modeManager.CurrentMode().(mode.InputOverMinibuffer); ok && o.OverMinibuffer() {
			modeManager.Cancel()
			return
		} else {
			modeManager.CancelAll()
		}

		// gecore.CancelManager().CancelTop()
		gecore.CancelManager().CancelAll()

		// macroMode.RootNode.Reset()
		keychord.ResetAllRootNodes()

		overlay.OverlayManager().Layout(Screen.Rect)

		gecore.Echo.AddText("Cancel")
	})

	// Quitting Mode
	//
	// ge/key.go
	//   ge/mode/mode.go
	//     ge/modes/quitting_mode.go
	//       gecore/quitguard_manager.go (manage quitguard list)
	//         editorleaf/editorleaf.go  (register to quitguard manager)
	//           editorleaf/quitguard.go
	quittingModeFactory := func() mode.Mode {
		return modes.NewQuittingMode(modeManager, func(qmKey *keychord.RootNode, qm *modes.QuittingMode) {

		})
	}
	rootKey.Bind("Ctrl+X", "Ctrl+C").Do(func() {
		modeManager.Push(quittingModeFactory())
		// gecore.Echo.AddText("In quitting mode")
	})

	// Ctrl+L:
	// 	- Redraw Screen and
	//  - Editorleaf Center view on line containing cursor
	// Bind.DoAlso
	rootKey.Bind("Ctrl+L").DoAlso(func() {
		// overlay.OverlayManager().Draw()
		screen.Get().Post(tcell.NewEventResize(screen.Get().Size()))
	})

	rootKey.Bind("Ctrl+Z").Do(func() { screen.Get().Suspend() })
	// F8: an interactive shell in the directory of the current workspace
	// (workspace_shell.go). `exit` returns to ge. Ctrl+Z above stops ge.
	rootKey.Bind("F8").Do(openWorkspaceShell)

	// ----------------------------
	// Execute extended command
	// ----------------------------
	rootKey.Bind("Esc", "x").Do(executeExtendedCommand)

	// -------------------
	// Keyboard macro
	// -------------------
	macroKey.Bind("Ctrl+X", "(").Do(func() {
		macroMode.StartRecording()
		gecore.Echo.AddText("Defining keyboard macro...")
	})
	macroKey.Bind("Ctrl+X", ")").Do(func() {
		macroMode.StopRecording()
		// gecore.Echo.AddText("Ignore empty macro")
		gecore.Echo.AddText("Keyboard macro defined")
	})
	macroKey.Bind("Ctrl+X", "e").Do(func() {
		macroModeManager.Push(macroMode)
		gecore.Echo.AddText("(Type e to repeat macro)")
	})

	// -----------------
	// ウインドウ操作
	// -----------------

	// Kill active view
	rootKey.Bind("Ctrl+X", "0").Do(func() {
		tree.GetActiveTree().DeleteWindow()
	})
	// Kill all views but active
	rootKey.Bind("Ctrl+X", "1").Do(func() {
		tree.GetActiveTree().DeleteOtherWindows([]string{"editorleaf"}, nil)
	})
	// Split active view vertically
	rootKey.Bind("Ctrl+X", "2").Do(func() {
		// top, _ := tree.GetActiveTree().InsertBottom(tree.GetActiveTree())
		// tree.SetActiveTree(top)
		tree.GetActiveTree().InsertBottom(tree.GetActiveTree())
	})
	// Split active view horizontally
	rootKey.Bind("Ctrl+X", "5").Do(func() {
		// left, _ := tree.GetActiveTree().InsertRight(tree.GetActiveTree())
		// tree.SetActiveTree(left)
		tree.GetActiveTree().InsertRight(tree.GetActiveTree())
	})
	// Switch the split direction of the active view
	rootKey.Bind("Ctrl+X", "8").Do(func() {
		tree.GetActiveTree().SwitchSplitDirection()
	})
	// Toggle maximize active view
	rootKey.Bind("Ctrl+X", "9").Do(func() {
		/*
			width, _ := screen.Get().Size()
			w := min(float32(width)*0.90, 128)
			r := w / float32(width)
			tree.GetActiveTree().ToggleMaximizeActive(r)
		*/
		tree.GetActiveTree().ToggleMaximizeActive(0.90)
	})

	// Cycle through views (C-x o)
	cycleThroughViews := func() {
		tr := tree.GetActiveTree()
		isMaximized := tr.IsMaximized()
		if isMaximized {
			tr.RestoreSplits()
		}
		tree.GetActiveTree().NextInCycle()
		if isMaximized {
			tr.MaximizeActive(0.90)
		}
	}
	// F5: the next leaf (window) of this RootTree. F6 / Alt+F6 go to the next
	// RootTree / workspace (keyset_workspace.go).
	rootKey.Bind("F7").Do(func() { cycleThroughViews() })
	rootKey.Bind("Ctrl+X", "o").Do(func() { cycleThroughViews() })

	leafOpModeFactory := func(switchWindow bool) mode.Mode {
		return modes.NewLeafOpMode(modeManager, `1234567890acdefgijmnopquwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ`, func(root *keychord.RootNode, vm *modes.LeafOpMode) {
			root.Bind("h").Do(vm.SplitHorizontally)
			root.Bind("v").Do(vm.SplitVertically)
			root.Bind("k").Do(vm.Remove)
			root.Bind("t").Do(vm.InsertTop)
			root.Bind("r").Do(vm.InsertRight)
			root.Bind("b").Do(vm.InsertBottom)
			root.Bind("l").Do(vm.InsertLeft)
			root.Bind("s").Do(vm.SwitchSplitDirection)
			root.Bind("Ctrl+N").Do(vm.NearestVSplitStepResizeIncrement)
			root.Bind("Down").Do(vm.NearestVSplitStepResizeIncrement)
			root.Bind("Ctrl+P").Do(vm.NearestVSplitStepResizeDecrement)
			root.Bind("Up").Do(vm.NearestVSplitStepResizeDecrement)
			root.Bind("Ctrl+F").Do(vm.NearestHSplitStepResizeIncrement)
			root.Bind("Right").Do(vm.NearestHSplitStepResizeIncrement)
			root.Bind("Ctrl+B").Do(vm.NearestHSplitStepResizeDecrement)
			root.Bind("Left").Do(vm.NearestHSplitStepResizeDecrement)
			root.BindKeyEvent(func(ev tcell.EventKey) (string, keychord.KeyDispatchTransition) {
				if vm.SelectName(ev) {
					return ev.Str(), keychord.DispatchExecuted
				}
				return "", keychord.DispatchNotFound
			})
		}, switchWindow)
	}
	// View operations mode
	rootKey.Bind("Ctrl+X", "w").Do(func() {
		modeManager.Push(leafOpModeFactory(false))
	})
	// Window size mode: C-c and an arrow key resize the active window and
	// enter the mode, in which the arrow keys go on resizing. See
	// window_resize_mode.go.
	bindWindowResizeEntry(rootKey)

	// Switch window mode: select a view by its label (the mode ends after the
	// selection). The splitter guides of the view operations mode are not drawn.
	rootKey.Bind("Ctrl+X", "Ctrl+O").Do(func() {
		modeManager.Push(leafOpModeFactory(true))
	})
}

func shouldCancelMode(ek tcell.EventKey) bool {
	if ek.Modifiers() != tcell.ModNone {
		return true
	}

	switch ek.Key() {
	case tcell.KeyUp,
		tcell.KeyDown,
		tcell.KeyLeft,
		tcell.KeyRight:
		return true
	}

	return false
}
