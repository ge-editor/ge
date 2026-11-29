package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/killbuffer"
	"github.com/ge-editor/gecore/screen"
	"github.com/ge-editor/gecore/state"
	"github.com/ge-editor/utils"
)

// Implements

type Command struct {
	CommandName        string
	CommandDescription string
	Run                func(ctx context.Context, args []string) (handled bool, err error)
}

func (c *Command) Name() string { return c.CommandName }

func (c *Command) Description() string { return c.CommandDescription }

func (c *Command) Execute(ctx context.Context, args []string) (bool, error) {
	if c.Run == nil {
		return false, nil
	}
	return c.Run(ctx, args)
}

func init() {

	excommand.RegisterGlobal(&Command{
		CommandName:        "info",
		CommandDescription: "Set editor information in kill-buffer.",
		Run: func(ctx context.Context, args []string) (bool, error) {
			s := fmt.Sprintf("%s\n\nExecutable Base Name: %q\n\nProcess ID: %d\n\n", ver(), utils.GetExecutableBaseName(), os.Getpid())

			size := screen.Get().Rect
			s += fmt.Sprintf("Screen Size: width: %d, height: %d\n\n", size.Width, size.Height)

			cwd, err := os.Getwd()
			if err != nil {
				s += fmt.Sprintf("Failed to get current directory: %v\n\n", err)
			} else {
				s += fmt.Sprintf("Current Directory: %s\n\n", cwd)
			}

			stateDir, err := state.StateDir()
			if err != nil {
				s += fmt.Sprintf("Failed to get state directory: %v\n\n", err)
			} else {
				s += fmt.Sprintf("State Directory: %s\n\n", stateDir)
			}

			configDir, err := os.UserConfigDir()
			if err != nil {
				s += fmt.Sprintf("Failed to get config directory: %v\n\n", err)
			} else {
				s += fmt.Sprintf("Config Directory: %s\n\n", configDir)
			}

			s += "editorleaf.BufferSets:\n"
			for i := 0; i < len(*editorleaf.BufferSets); i++ {
				bs := (*editorleaf.BufferSets)[i]
				s += fmt.Sprintf("- %02d: %s (Metas: %d)\n", i, bs.GetPath(), len(bs.GetMetas()))
			}
			s += "\n"

			// Convert string to [][]byte
			r, _ := editorleaf.SplitRows([]byte(s))
			killbuffer.KillBuffer.PushKillBuffer(r.BytesArray(), []byte{'\n'})

			return true, nil
		},
	})

}
