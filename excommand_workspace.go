package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/pathscope"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gecore/workspace"
	"github.com/ge-editor/keychord"
	"github.com/ge-editor/theme"
	"github.com/ge-editor/utils"
)

// completingCommand is a Command that completes its argument in the ESC x
// popup. It is a separate type because every command that has CompleteArgs is
// treated as an excommand.ArgCompleter.
type completingCommand struct {
	Command
	Complete func(input string) []string

	// Continue, if set, reports the candidates that take more words: Enter
	// on one of them lists its own candidates instead of running the
	// command (excommand.ArgContinuer).
	Continue func(arg string) bool

	// Confirm makes Enter on a candidate only write it into the input;
	// Enter again runs the command (excommand.ArgConfirmer).
	Confirm bool
}

func (c *completingCommand) CompleteArgs(input string) []string { return c.Complete(input) }

// ContinueArg implements excommand.ArgContinuer.
func (c *completingCommand) ContinueArg(arg string) bool {
	return c.Continue != nil && c.Continue(arg)
}

// ConfirmArg implements excommand.ArgConfirmer.
func (c *completingCommand) ConfirmArg() bool { return c.Confirm }

func init() {
	excommand.RegisterGlobal(&Command{
		CommandName: "workspace-save",
		// CommandAliases:     []string{"save-workspace"},
		CommandDescription: "Save the workspace: workspace-save [FILE]",
		Run: func(ctx context.Context, args []string) (bool, error) {
			w := workspace.Current()
			if w == nil {
				return true, nil
			}
			file := commandArgText(args, "workspace-save", "save-workspace")
			switch {
			case file != "":
				// Like C-x C-w: ".ge-workspace" is appended, an existing
				// file is only overwritten after a y/n.
				chooseWorkspaceFile(w, file, false, func(chosen bool) {
					if chosen {
						saveWorkspaceNow(w)
					}
				})
			case w.NeedsFile():
				// No file was chosen yet (or the default workspace was
				// renamed): ask for one. Empty input saves to the state
				// directory (the renamed default workspace: it is the
				// default workspace again).
				promptWorkspaceFile(w, func(bool) { saveWorkspaceNow(w) })
			default:
				saveWorkspaceNow(w)
			}
			return true, nil
		},
	})

	excommand.RegisterGlobal(&completingCommand{
		Command: Command{
			CommandName: "workspace-or-roottree-rename",
			// CommandAliases: []string{"rename-workspace", "roottree-rename"},
			CommandDescription: "Rename a workspace or RootTree: workspace-or-roottree-rename " +
				"WORKSPACE|WORKSPACE.ROOTTREE [NEWNAME]",
			Run: runWorkspaceRename,
		},
		Complete: completeRenameTargets,
		// A target is followed by the new name ("ge.main " + NEWNAME); Enter
		// without it asks for the name.
		Continue: func(string) bool { return true },
	})

	excommand.RegisterGlobal(&completingCommand{
		Command: Command{
			CommandName: "workspace-set-scope",
			// CommandAliases: []string{"set-workspace-scope"},
			CommandDescription: "Show or set the PathScope of the workspace: " +
				"workspace-set-scope [FEATURE] [all|workspaces|current|inherit]",
			Run: runWorkspaceScope,
		},
		Complete: completeWorkspaceScope,
		// A feature is followed by its value ("mark" -> "mark all"); a
		// chosen value is run by Enter again.
		Continue: func(arg string) bool { return pathscope.Feature(arg).Known() },
		Confirm:  true,
	})
}

// commandArgText returns the argument text of an ESC x command. ESC x passes
// the raw input ("workspace-save foo") as one element; a leading command name
// is removed.
func commandArgText(args []string, names ...string) string {
	text := strings.TrimSpace(strings.Join(args, " "))
	first, rest, _ := strings.Cut(text, " ")
	for _, n := range names {
		if strings.EqualFold(first, n) {
			return strings.TrimSpace(rest)
		}
	}
	return text
}

// saveWorkspaceNow writes w and reports the file in the echo area.
func saveWorkspaceNow(w *workspace.Workspace) {
	if err := w.Save(); err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	gecore.Echo.AddText("Wrote " + w.FilePath)
}

// ----------------------------------------------------------------------
// workspace-or-roottree-rename
// ----------------------------------------------------------------------

// renameTarget is a workspace ("ge") or a RootTree ("ge.main"). The name is
// the display name ("a/ge", "a/ge.main" when two workspaces are named ge; see
// workspace.DisplayName).
type renameTarget struct {
	name string // "workspace-name" or "workspace-name.roottreename"
	w    *workspace.Workspace
	rt   *tree.RootTreeStruct // nil: the workspace itself
	// alias is the plain name of a workspace that has a display name of
	// its own ("ge" for "a/ge"): it is accepted when typed (the current
	// workspace wins when several have it), but not offered by completion.
	alias bool
}

func renameTargets() []renameTarget {
	var targets []renameTarget
	all := workspace.All()
	names := workspace.DisplayNames(workspace.OpenRefs()) // in the order of All
	for i, w := range all {
		shown := w.Name
		if i < len(names) {
			shown = names[i]
		}
		targets = append(targets, renameTarget{name: shown, w: w})
		for _, rt := range w.RootTrees {
			targets = append(targets, renameTarget{name: shown + workspace.NameSeparator + rt.Name, w: w, rt: rt})
		}
		if shown != w.Name {
			targets = append(targets, renameTarget{name: w.Name, w: w, alias: true})
			for _, rt := range w.RootTrees {
				targets = append(targets, renameTarget{name: workspace.QualifiedName(w, rt), w: w, rt: rt, alias: true})
			}
		}
	}
	return targets
}

// completeRenameTargets lists the workspaces and RootTrees that match input
// (utils.MatchRank), the better matches first. It only completes the first
// argument: once a space is typed the new name follows.
func completeRenameTargets(input string) []string {
	input = strings.TrimSpace(input)
	if strings.ContainsAny(input, " \t") {
		return nil
	}
	var names []string
	seen := map[string]bool{}
	for _, t := range renameTargets() {
		if !t.alias && !seen[t.name] {
			seen[t.name] = true
			names = append(names, t.name)
		}
	}
	return utils.FilterRanked(names, input, 0)
}

// findRenameTarget splits text into a target and the rest ("ge.main extra"
// -> ge.main, "extra"). The longest target name wins, so names that contain
// spaces work. A display name ("a/ge") names one workspace; the plain name of
// workspaces that share it ("ge") is the current one, if it is one of them.
func findRenameTarget(text string) (renameTarget, string, error) {
	targets := renameTargets()
	sort.SliceStable(targets, func(i, j int) bool { return len(targets[i].name) > len(targets[j].name) })

	var matches []renameTarget
	rest := ""
	for _, t := range targets {
		var r string
		switch {
		case text == t.name:
		case strings.HasPrefix(text, t.name+" "):
			r = strings.TrimSpace(text[len(t.name)+1:])
		default:
			continue
		}
		if len(matches) > 0 && len(t.name) != len(matches[0].name) {
			break
		}
		matches = append(matches, t)
		rest = r
	}
	switch len(matches) {
	case 0:
		return renameTarget{}, "", fmt.Errorf("unknown workspace or RootTree: %s", text)
	case 1:
		return matches[0], rest, nil
	}
	cur := workspace.Current()
	var current []renameTarget
	for _, t := range matches {
		if t.w == cur {
			current = append(current, t)
		}
	}
	if len(current) == 1 {
		return current[0], rest, nil
	}
	// Several workspaces have the plain name: name them as the menu does.
	var shown []string
	for _, t := range matches {
		shown = append(shown, workspace.DisplayName(t.w))
	}
	return renameTarget{}, "", fmt.Errorf("%s is ambiguous: %s", matches[0].name, strings.Join(shown, ", "))
}

func runWorkspaceRename(ctx context.Context, args []string) (bool, error) {
	text := commandArgText(args, "workspace-or-roottree-rename", "workspace-rename", "rename-workspace", "roottree-rename")
	if text == "" {
		// The current workspace.
		w := workspace.Current()
		if w == nil {
			return true, nil
		}
		promptRename(renameTarget{name: workspace.DisplayName(w), w: w}, "", false)
		return true, nil
	}
	t, newName, err := findRenameTarget(text)
	if err != nil {
		echoWorkspaceError(err.Error())
		return true, nil
	}
	if newName == "" {
		promptRename(t, "", false)
		return true, nil
	}
	if err := renameTargetTo(t, newName); nameRefused(err) {
		// Not accepted: ask for the name again, starting from what was typed.
		promptRename(t, newName, true)
	}
	return true, nil
}

// promptRename asks for the new name in the minibuffer, starting from initial
// (the old name when initial is empty). A name that contains "." is refused
// with a message and asked for again, starting from what was typed (retry
// marks such a second asking in the prompt). C-g gives up.
func promptRename(t renameTarget, initial string, retry bool) {
	mb := editorleaf.MinibufferManager()
	if initial == "" {
		initial = t.w.Name
		if t.rt != nil {
			initial = t.rt.Name
		}
	}
	session := editorleaf.NewSession(fmt.Sprintf("Rename %s to%s: ", t.name, nameRetryNote(retry)), func(km *keychord.RootNode, miniEditor *editorleaf.Editorleaf) {
		KeysetMinibufferCommon(km, miniEditor)
		km.Bind("Enter").Do(func() {
			bytes, _, _ := mb.GetBytes()
			name := strings.TrimSpace(string(bytes))
			mb.Close()
			if err := renameTargetTo(t, name); nameRefused(err) {
				promptRename(t, name, true)
			}
		})
	})
	mb.Start(session, nil)
	mb.SetString(initial)
	mb.Editor().MoveCursorEndOfFile()
}

// nameRetryNote is added to the prompt of a name that is asked for again
// because the name that was typed contained the name separator (".") or a
// character that a file name cannot have, so that the reason stays visible
// while the user types.
func nameRetryNote(retry bool) string {
	if !retry {
		return ""
	}
	return fmt.Sprintf(" (no %s%s)", workspace.NameSeparator, workspace.InvalidNameChars)
}

// nameRefused reports whether err refused a typed name for a character it
// contains (workspace.ErrNameSeparator, workspace.ErrInvalidNameChar): the
// prompt asks again, starting from what was typed.
func nameRefused(err error) bool {
	return errors.Is(err, workspace.ErrNameSeparator) || errors.Is(err, workspace.ErrInvalidNameChar)
}

// renameTargetTo renames t and reports the result in the echo area. The
// error is returned too, so that a prompt can ask again when the name
// contained "." (errors.Is(err, workspace.ErrNameSeparator)).
func renameTargetTo(t renameTarget, newName string) error {
	newName = strings.TrimSpace(newName)
	var err error
	newQualified := newName
	if t.rt == nil {
		err = t.w.Rename(newName)
	} else {
		err = t.w.RenameRootTree(t.rt, newName)
		newQualified = workspace.QualifiedDisplayName(t.w, t.rt)
	}
	if err != nil {
		gecore.Echo.AddText("⚠" + err.Error()).WithStyle(theme.ColorEchoRed)
		return err
	}
	if t.rt == nil {
		newQualified = workspace.DisplayName(t.w) // with its folders when the new name is shared
	}
	msg := fmt.Sprintf("Renamed %s to %s", t.name, newQualified)
	if t.rt == nil && t.w.PathDecided() && !t.w.IsDefault() {
		// The name of a saved workspace is the name of its file, which was
		// renamed with it (workspace.Rename).
		msg += " (file: " + displayWorkspacePath(t.w.FilePath) + ")"
	}
	gecore.Echo.AddText(msg)
	return nil
}

// ----------------------------------------------------------------------
// workspace-set-scope
// ----------------------------------------------------------------------

// scopeInherit removes an entry: the feature follows the default again (or
// the default is removed).
const scopeInherit = "inherit"

// scopeValues lists what can be given as a value, for completion.
func scopeValues() []string {
	var values []string
	for _, k := range pathscope.Kinds() {
		values = append(values, string(k))
	}
	return append(values, scopeInherit)
}

// parseScopeValue reads a value: a scope name (or a unique prefix of one), or
// "inherit", which is the empty kind.
func parseScopeValue(s string) (pathscope.Kind, error) {
	if strings.EqualFold(strings.TrimSpace(s), scopeInherit) {
		return "", nil
	}
	return pathscope.ParseKind(s)
}

// describeWorkspaceScope shows the setting of w:
//
//	Scope  default: current  mark: current (session)  recent: all
//
// The default is "-" when it is not set; the features show the kind that
// applies to them, "(session)" when it was chosen in this run of ge ("|all"
// in the Mark list, explorer-scope, ...) and is not saved.
func describeWorkspaceScope(w *workspace.Workspace) string {
	s := w.ScopeSettings()
	def := "-"
	if s.Default != "" {
		def = string(s.Default)
	}
	parts := []string{"default: " + def}
	for _, f := range pathscope.Features() {
		parts = append(parts, fmt.Sprintf("%s: %s", f, describeFeatureScope(w, f)))
	}
	return "Scope  " + strings.Join(parts, "  ")
}

// describeFeatureScope is the kind of f in w, with "(session)" when it was
// chosen in this run of ge.
func describeFeatureScope(w *workspace.Workspace, f pathscope.Feature) string {
	if k, ok := w.SessionScope(f); ok {
		return string(k) + " (session)"
	}
	return string(w.ConfiguredScope(f))
}

// runWorkspaceScope implements
//
//	workspace-set-scope                  show the setting
//	workspace-set-scope mark             show the scope of the feature
//	workspace-set-scope current          set the default of the workspace
//	workspace-set-scope mark all         set the scope of a feature
//	workspace-set-scope mark inherit     remove the entry of a feature
//
// The change is saved with the workspace by the auto-save. It drops the kind
// chosen in this run of ge for the feature (all of them for the default),
// so that the setting applies at once.
func runWorkspaceScope(ctx context.Context, args []string) (bool, error) {
	w := workspace.Current()
	if w == nil {
		return true, nil
	}
	fields := strings.Fields(commandArgText(args, "workspace-set-scope", "workspace-scope", "set-workspace-scope"))
	switch len(fields) {
	case 0:
		gecore.Echo.AddText(describeWorkspaceScope(w))
	case 1:
		if f := pathscope.Feature(fields[0]); f.Known() {
			gecore.Echo.AddText(fmt.Sprintf("Scope[%s]: %s", f, describeFeatureScope(w, f)))
			return true, nil
		}
		setWorkspaceScope(w, "", fields[0])
	case 2:
		setWorkspaceScope(w, pathscope.Feature(fields[0]), fields[1])
	default:
		echoWorkspaceError("usage: workspace-set-scope [FEATURE] [all|workspaces|current|inherit]")
	}
	return true, nil
}

// setWorkspaceScope sets the scope of feature f (empty: the default) to the
// value text and reports it in the echo area.
func setWorkspaceScope(w *workspace.Workspace, f pathscope.Feature, value string) {
	k, err := parseScopeValue(value)
	if err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	if err := w.SetScope(f, k); err != nil {
		echoWorkspaceError(err.Error())
		return
	}
	name := string(f)
	if name == "" {
		name = "default"
	}
	shown := string(k)
	if k == "" {
		shown = scopeInherit
	}
	gecore.Echo.AddText(fmt.Sprintf("Scope[%s]: %s", name, shown))
}

// completeWorkspaceScope completes the argument. The first word is a feature
// or a value for the default; after a feature comes its value. The candidates
// are whole arguments ("mark all"). Enter on a feature lists its values
// (completingCommand.Continue), led by the feature alone, which shows its
// scope.
func completeWorkspaceScope(input string) []string {
	first, rest, hasSpace := strings.Cut(strings.TrimLeft(input, " \t"), " ")
	var items []string
	if !hasSpace {
		var all []string
		for _, f := range pathscope.Features() {
			all = append(all, string(f))
		}
		all = append(all, scopeValues()...)
		return utils.FilterRanked(all, first, 0)
	}
	if !pathscope.Feature(first).Known() {
		return nil
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		items = append(items, first)
	}
	for _, v := range utils.FilterRanked(scopeValues(), rest, 0) {
		items = append(items, first+" "+v)
	}
	return items
}
