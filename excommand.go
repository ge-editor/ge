package main

import (
	"context"
	"fmt"
	"os"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/gecore/excommand"
	"github.com/ge-editor/gecore/killbuffer"
	"github.com/ge-editor/gecore/state"
)

// Implements

type Command struct {
	CommandName string
	// CommandAliases     []string
	CommandDescription string
	Run                func(ctx context.Context, args []string) (handled bool, err error)
}

func (c *Command) Name() string { return c.CommandName }

// func (c *Command) Aliases() []string   { return c.CommandAliases }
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
			l := len(*editorleaf.BufferSets)
			s := ver() + "\n\n"

			cwd, err := os.Getwd()
			if err != nil {
				s += fmt.Sprintf("Failed to get current directory: %v\n\n", err)
			} else {
				s += fmt.Sprintf("Current Directory: %s\n\n", cwd)
			}

			dir, err := state.StateDir()
			if err != nil {
				s += fmt.Sprintf("Failed to get state directory: %v\n\n", err)
			} else {
				s += fmt.Sprintf("State Directory: %s\n\n", dir)
			}

			s += "editorleaf.BufferSets:\n"
			for i := 0; i < l; i++ {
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
