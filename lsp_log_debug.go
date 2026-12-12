//go:build debug

package main

import (
	"fmt"

	"github.com/ge-editor/gelog"
)

func init() {
	lspLogf = func(format string, args ...any) {
		gelog.Debug(fmt.Sprintf(format, args...))
	}
}
