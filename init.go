// ge/init.go

package main

import (
	"os"
	"path/filepath"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/explorerleaf"
	"github.com/ge-editor/gecore/lang"
	"github.com/ge-editor/gecore/tree"
	"github.com/ge-editor/gelog"
	"github.com/ge-editor/language/mode"
	"github.com/ge-editor/utils"
)

func init() {
	path, _ := os.Executable()
	base := filepath.Base(path)
	if name := utils.ExecutableNameOverride(); name != "" {
		base = name // --exe-name: a log of its own
	}
	gelog.InitLogger(filepath.Join(filepath.Dir(path), base+".log"), 1)

	// ----------------------------------
	// lang Mode
	// ----------------------------------

	// Register default lang Mode
	lang.Modes.Register(mode.NewFundamental())
	// Register lang Mode
	lang.Modes.Register(mode.NewGoMode())
	lang.Modes.Register(mode.NewJavaScriptMode())
	lang.Modes.Register(mode.NewTypeScriptMode())
	lang.Modes.Register(mode.NewTSXMode())
	lang.Modes.Register(mode.NewCMode())
	lang.Modes.Register(mode.NewCppMode())
	lang.Modes.Register(mode.NewPHPMode())
	lang.Modes.Register(mode.NewMarkdownMode())
	lang.Modes.Register(mode.NewHTMLMode())
	lang.Modes.Register(mode.NewCSSMode())
	lang.Modes.Register(mode.NewSCSSMode())
	lang.Modes.Register(mode.NewOrgMode())

	// ----------------------------------
	// tree Leaf
	// ----------------------------------
	tree.LeafTypes = tree.NewLeafTypes()

	// Register Default User View
	err := tree.LeafTypes.Register(func() tree.LeafType {
		return editorleaf.NewLeafType(KeysetEditorleaf)
	}, 0, "editorleaf")
	if err != nil {
		gelog.Error("LeafType already registered", "err", err)
	}

	err = tree.LeafTypes.Register(func() tree.LeafType {
		return explorerleaf.NewLeafType(KeysetExplorerleaf)
	}, 10, "explorerleaf")
	if err != nil {
		gelog.Error("LeafType already registered", "err", err)
	}

	// Register User Views

}
