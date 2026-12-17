// Command ge-remote is the client of a running ge: it opens files, switches
// workspaces, and reads or writes buffers through ge's socket.
//
// It is built apart from the editor on purpose. It imports only
// gecore/remote (standard library only), so no terminal, key or editor
// package is initialized and standard output stays clean for
//
//	ge-remote --get-buffer > out.go
package main

import (
	"fmt"
	"os"

	"github.com/ge-editor/gecore/remote"
)

func main() {
	if len(os.Args) == 1 {
		// Nothing asked: show the usage (on stderr, with the failure status).
		fmt.Fprint(os.Stderr, remote.Usage)
		os.Exit(int(remote.ExitInvalidArgument))
	}
	opts := remote.ParseArgs(os.Args[1:])
	os.Exit(int(remote.Run(opts, os.Stdin, os.Stdout, os.Stderr)))
}
