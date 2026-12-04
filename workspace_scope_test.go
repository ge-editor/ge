package main

import (
	"slices"
	"testing"

	"github.com/ge-editor/gecore/excommand"
)

// Enter on a feature of workspace-set-scope lists its values; it does not
// run the command (which would only show the scope of the feature).
func TestWorkspaceSetScopeFeatureContinues(t *testing.T) {
	c := excommand.Find(excommand.GlobalCommands(), "workspace-set-scope")
	if c == nil {
		t.Fatal("no workspace-set-scope")
	}
	p := excommand.NewPrompt(func() []excommand.ExCommand { return []excommand.ExCommand{c} })

	items := p.Update("workspace-set-scope ")
	i := slices.Index(items, "mark")
	if i < 0 {
		t.Fatalf("no mark in %v", items)
	}
	a := p.Enter("workspace-set-scope ", i)
	if a.Kind != excommand.ActionFill || a.Text != "workspace-set-scope mark " {
		t.Fatalf("Enter(mark) = %+v", a)
	}

	items = p.Update(a.Text)
	if len(items) == 0 || items[0] != "mark" || !slices.Contains(items, "mark all") {
		t.Fatalf("values of mark: %v", items)
	}
	if a := p.Enter(a.Text, 0); a.Kind != excommand.ActionRun || a.Input != "workspace-set-scope mark" {
		t.Fatalf("Enter(mark alone) = %+v", a)
	}

	// A value is written into the input; Enter again runs it.
	items = p.Update("workspace-set-scope mark ")
	i = slices.Index(items, "mark all")
	a = p.Enter("workspace-set-scope mark ", i)
	if a.Kind != excommand.ActionFill || a.Text != "workspace-set-scope mark all" {
		t.Fatalf("Enter(mark all) = %+v", a)
	}
	if items := p.Update(a.Text); len(items) != 0 {
		t.Fatalf("after the fill: %v", items)
	}
	if a := p.Enter(a.Text, -1); a.Kind != excommand.ActionRun || a.Input != "workspace-set-scope mark all" {
		t.Fatalf("Enter again = %+v", a)
	}

	items = p.Update("workspace-set-scope ")
	i = slices.Index(items, "current")
	if a := p.Enter("workspace-set-scope ", i); a.Kind != excommand.ActionFill || a.Text != "workspace-set-scope current" {
		t.Fatalf("Enter(current) = %+v", a)
	}
}

// Enter on a target of workspace-or-roottree-rename waits for the new name.
func TestWorkspaceRenameTargetContinues(t *testing.T) {
	c := excommand.Find(excommand.GlobalCommands(), "workspace-or-roottree-rename")
	if c == nil {
		t.Fatal("no workspace-or-roottree-rename")
	}
	ac, ok := c.(excommand.ArgContinuer)
	if !ok || !ac.ContinueArg("ge.main") {
		t.Fatal("a target does not continue")
	}
}
