package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/tree"
)

// selectLeafCommand shows another leaf type (editorleaf, explorerleaf, ...)
// in the current pane. The leaf it replaces is parked in the pane, not
// closed: select its type again to get it back with its state.
type selectLeafCommand struct{}

func (selectLeafCommand) Name() string      { return "select-leaf" }
func (selectLeafCommand) Aliases() []string { return nil }
func (selectLeafCommand) Description() string {
	return "Show the selected leaf type in the current pane."
}

func (selectLeafCommand) Execute(ctx context.Context, args []string) (bool, error) {
	if len(args) == 0 {
		return true, fmt.Errorf("select-leaf: leaf type required (%s)", strings.Join(tree.LeafTypes.Names(), ", "))
	}
	input := strings.TrimSpace(strings.Join(args, " "))
	// ESC-X may pass the raw command line as one argument. Strip the command
	// name when it is included so only the leaf type reaches the resolver.
	input = strings.TrimSpace(strings.TrimPrefix(input, "select-leaf "))
	name, err := resolveLeafTypeName(input)
	if err != nil {
		return true, err
	}
	active := tree.GetActiveTree()
	if active == nil {
		return true, fmt.Errorf("select-leaf: there is no active window")
	}
	if err := active.SelectLeaf(name); err != nil {
		return true, err
	}
	gecore.Echo.AddText("Leaf: " + name)
	return true, nil
}

// CompleteArgs implements excommand.ArgCompleter.
func (selectLeafCommand) CompleteArgs(input string) []string {
	var out []string
	for _, n := range tree.LeafTypes.Names() {
		if strings.HasPrefix(strings.ToLower(n), strings.ToLower(input)) {
			out = append(out, n)
		}
	}
	return out
}

// resolveLeafTypeName accepts a registered name or a unique prefix of one.
func resolveLeafTypeName(input string) (string, error) {
	names := tree.LeafTypes.Names()
	for _, n := range names {
		if strings.EqualFold(n, input) {
			return n, nil
		}
	}
	var hits []string
	for _, n := range names {
		if strings.HasPrefix(strings.ToLower(n), strings.ToLower(input)) {
			hits = append(hits, n)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return "", fmt.Errorf("select-leaf: unknown leaf type %q (%s)", input, strings.Join(names, ", "))
	}
	return "", fmt.Errorf("select-leaf: %q is ambiguous (%s)", input, strings.Join(hits, ", "))
}

func init() {
	excommand.RegisterGlobal(selectLeafCommand{})
}
