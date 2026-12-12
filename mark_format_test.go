package main

import "testing"

func TestFileLabel(t *testing.T) {
	const home = "/home/u"
	cases := []struct {
		path, home, want string
	}{
		{"/home/u/ge/main.go", home, "ge/main.go"},       // the folder one level up
		{"/home/u/notes.txt", home, "~/notes.txt"},       // directly in home
		{"/home/u/a/b/c.go", home, "b/c.go"},             // only one level
		{"/home/u/notes.txt", home + "/", "~/notes.txt"}, // home with a trailing slash
		{"/main.go", home, "/main.go"},                   // directly in the root
		{"/home/u2/x.go", home, "u2/x.go"},               // not home, though it starts like it
		{"/a/b/c.go", "", "b/c.go"},                      // home unknown
		{"main.go", home, "main.go"},                     // no folder
	}
	for _, c := range cases {
		if got := fileLabel(c.path, c.home); got != c.want {
			t.Errorf("fileLabel(%q, %q) = %q, want %q", c.path, c.home, got, c.want)
		}
	}
}
