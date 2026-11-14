package main

import (
	"testing"

	"github.com/ge-editor/editorleaf"
)

func TestCompletionLine(t *testing.T) {
	for _, tc := range []struct {
		in   editorleaf.CompletionItem
		want string
	}{
		{editorleaf.CompletionItem{Label: "Println", Kind: "func", Detail: "func(a ...any)"}, "Println  func  func(a ...any)"},
		{editorleaf.CompletionItem{Label: "Print", Kind: "func"}, "Print  func"},
		{editorleaf.CompletionItem{Label: "x", Detail: "int"}, "x  int"},
		{editorleaf.CompletionItem{Label: "y"}, "y"},
	} {
		if got := completionLine(tc.in); got != tc.want {
			t.Errorf("completionLine(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
