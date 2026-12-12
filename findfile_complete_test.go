package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHasSiblingWithPrefix(t *testing.T) {
	dir := t.TempDir()
	mk := func(name string, isDir bool) {
		p := filepath.Join(dir, name)
		var err error
		if isDir {
			err = os.Mkdir(p, 0o755)
		} else {
			err = os.WriteFile(p, nil, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	mk(".git", true)
	mk(".gitignore", false)
	mk("src", true)
	mk("scratch.txt", false) // has the letters of "src", but does not begin with them
	mk("ge", true)
	mk("gecore.go", false)
	mk("docs", true)
	mk("docs2", true)
	mk("only", true)
	mk("..data", true) // a name that begins with ".."

	sep := string(filepath.Separator)
	for typed, want := range map[string]bool{
		".git":       true, // .git/ and .gitignore
		"ge":         true, // ge/ and gecore.go
		"docs":       true, // docs/ and docs2/
		"src":        false,
		"only":       false,
		".git" + sep: false, // complete already
		"gone":       false,
		".":          true,  // .git/ and .gitignore: "." is not complete
		"..":         true,  // ..data: ".." is not complete either
		"..d":        true,  // ..data/ begins with it
		"..data":     false, // the only one of that name: complete with "/"
		"":           false,
	} {
		path := dir + sep + typed
		if got := hasSiblingWithPrefix(path); got != want {
			t.Errorf("hasSiblingWithPrefix(%q) = %v, want %v", path, got, want)
		}
	}

	// A relative path is looked up in the current directory.
	t.Chdir(dir)
	if !hasSiblingWithPrefix(".git") || hasSiblingWithPrefix("src") {
		t.Error("relative paths")
	}

	// "." alone is the current directory; "dir/." is looked up in dir.
	if !hasSiblingWithPrefix(".") || !hasSiblingWithPrefix("."+sep+".") {
		t.Error(`"." with hidden entries around`)
	}

	// With no hidden entries "." can only be the directory: it gets its "/".
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if hasSiblingWithPrefix(plain+sep+".") || hasSiblingWithPrefix(plain+sep+"..") {
		t.Error(`"." and ".." with no hidden entries`)
	}

	// ".." alone is looked up in the current directory, which has "..data".
	t.Chdir(dir)
	if !hasSiblingWithPrefix("..") || !hasSiblingWithPrefix("."+sep+"..") {
		t.Error(`".." with "..data" around`)
	}
}

func TestExpandTilde(t *testing.T) {
	oldHome, oldLookup := userHomeDir, lookupUserHome
	defer func() { userHomeDir, lookupUserHome = oldHome, oldLookup }()

	asked := map[string]int{}
	userHomeDir = func() (string, error) { return "/home/me", nil }
	lookupUserHome = func(name string) (string, error) {
		asked[name]++
		if name == "alice" {
			return "/home/alice", nil
		}
		return "", os.ErrNotExist
	}
	userHomeCacheMu.Lock()
	clear(userHomeCache)
	userHomeCacheMu.Unlock()

	sep := string(filepath.Separator)

	for in, want := range map[string]string{
		"":              "",
		"~":             "/home/me",
		"~/":            "/home/me/", // the trailing separator tells a directory
		"~/ge":          "/home/me/ge",
		"~/ge/":         "/home/me/ge/",
		"~/ge/.":        "/home/me/ge/.",
		"~" + sep + "x": "/home/me" + sep + "x",
		"~alice":        "/home/alice", // another user
		"~alice/":       "/home/alice/",
		"~alice/x/y":    "/home/alice/x/y",
		"~bob":          "~bob", // no such user: a name
		"~bob/y":        "~bob/y",
		"~a":            "~a",     // typed so far
		`\~alice`:       "~alice", // escaped: the name, though there is a user
		`\~x`:           "~x",
		`\~`:            "~",
		`\~/x`:          "~/x", // a directory "~" in the current directory
		"a/~":           "a/~", // only the first letter counts
		"/etc/~alice":   "/etc/~alice",
		"./~alice":      "./~alice",
	} {
		if got := expandTilde(in); got != want {
			t.Errorf("expandTilde(%q) = %q, want %q", in, got, want)
		}
	}

	// A name is asked once, whether it was found or not.
	for i := 0; i < 3; i++ {
		expandTilde("~bob")
		expandTilde("~alice")
	}
	if asked["bob"] != 1 || asked["alice"] != 1 {
		t.Errorf("lookups: %v", asked)
	}

	// Without a home directory the path is left as it is.
	userHomeDir = func() (string, error) { return "", os.ErrNotExist }
	if got := expandTilde("~/x"); got != "~/x" {
		t.Errorf("no home: %q", got)
	}
}

func TestFindFileInitial(t *testing.T) {
	for _, tc := range []struct{ cwd, home, want string }{
		{"/home/me/ge", "/home/me", "~/ge/"},
		{"/home/me", "/home/me", "~/"},
		{"/home/mex/ge", "/home/me", "/home/mex/ge/"}, // not in the home directory
		{"/tmp/x", "/home/me", "/tmp/x/"},
		{"/tmp/x", "", "/tmp/x/"},
		{"/", "/home/me", "/"},
		{"", "/home/me", ""},
	} {
		cwd, home, want := filepath.FromSlash(tc.cwd), filepath.FromSlash(tc.home), filepath.FromSlash(tc.want)

		if got := findFileInitial(cwd, home); got != want {
			t.Errorf("findFileInitial(%q, %q) = %q, want %q", cwd, home, got, want)
		}
	}
}
