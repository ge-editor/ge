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
	mk("lib", true)
	mk("LIBRARY.md", false) // begins with "lib" in another case

	// has is hasSiblingWithPrefix for the typed path, as the C-x C-f
	// handler calls it.
	has := func(path string) bool {
		t.Helper()
		listDir, name := findFileListTarget(path)
		info, _ := os.Stat(expandTilde(path))
		return hasSiblingWithPrefix(listDir, name, info)
	}

	sep := string(filepath.Separator)
	for typed, want := range map[string]bool{
		".git":       true, // .git/ and .gitignore
		"ge":         true, // ge/ and gecore.go
		"docs":       true, // docs/ and docs2/
		"lib":        true, // lib/ and LIBRARY.md: the list ignores case
		"src":        false,
		"only":       false,
		".git" + sep: false, // complete already
		"gone":       false,
		".":          true,  // ".." is always next to it
		"..":         true,  // ..data: ".." is not complete either
		"..d":        true,  // ..data/ begins with it
		"..data":     false, // the only one of that name: complete with "/"
		"":           false,
	} {
		path := dir + sep + typed
		if got := has(path); got != want {
			t.Errorf("hasSiblingWithPrefix(%q) = %v, want %v", path, got, want)
		}
	}

	// A relative path is looked up in the current directory.
	t.Chdir(dir)
	if !has(".git") || has("src") {
		t.Error("relative paths")
	}

	// "." alone is the current directory; "dir/." is looked up in dir.
	if !has(".") || !has("."+sep+".") {
		t.Error(`"." with hidden entries around`)
	}

	// With no hidden entries "." is still not complete: ".." begins with it,
	// though os.ReadDir does not list it. ".." can only be the directory.
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "a.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !has(plain+sep+".") || has(plain+sep+"..") {
		t.Error(`"." and ".." with no hidden entries`)
	}
	if !has("/.") {
		t.Error(`"/." is not complete either`)
	}

	// ".." alone is looked up in the current directory, which has "..data".
	t.Chdir(dir)
	if !has("..") || !has("."+sep+"..") {
		t.Error(`".." with "..data" around`)
	}

	// The entry that is the typed path itself, in another case (a file
	// system that ignores case, where "Only" is "only"), is not another one.
	only, err := os.Stat(filepath.Join(dir, "only"))
	if err != nil {
		t.Fatal(err)
	}
	if hasSiblingWithPrefix(dir, "Only", only) {
		t.Error(`"Only" for "only/" itself`)
	}
}

func TestFindFileListTarget(t *testing.T) {
	oldHome, oldLookup := userHomeDir, lookupUserHome
	defer func() { userHomeDir, lookupUserHome = oldHome, oldLookup }()
	userHomeDir = func() (string, error) { return "/home/me", nil }
	lookupUserHome = func(name string) (string, error) {
		if name == "alice" {
			return "/home/alice", nil
		}
		return "", os.ErrNotExist
	}
	userHomeCacheMu.Lock()
	clear(userHomeCache)
	userHomeCacheMu.Unlock()

	for _, tc := range []struct{ in, dir, name string }{
		{"", ".", ""},
		{".", ".", "."},
		{"..", ".", ".."},
		{"/a/b/.", "/a/b/", "."},
		{"/a/b/", "/a/b/", ""},
		{"/a/link/../x", "/a/link/../", "x"}, // not cleaned: link/.. of the file system
		{"~", ".", "~"},                      // names of the current directory ("~backup")
		{"~alice", ".", "~alice"},
		{"~bob", ".", "~bob"},
		{"~/", "/home/me/", ""},
		{"~/ge/.g", "/home/me/ge/", ".g"},
		{"~alice/x", "/home/alice/", "x"},
		{`\~alice`, ".", "~alice"},
		{"sub/~x", "sub/", "~x"},
	} {
		dir, name := findFileListTarget(tc.in)
		if dir != tc.dir || name != tc.name {
			t.Errorf("findFileListTarget(%q) = %q, %q, want %q, %q", tc.in, dir, name, tc.dir, tc.name)
		}
	}

	for in, want := range map[string]string{
		"~alice":  `\~alice`, // a user: the name of the entry is escaped
		"~alice/": `\~alice/`,
		"~bob":    "~bob", // no such user: a name already
		"~":       `\~`,
		"a~":      "a~",
	} {
		if got := escapeTildeName(in); got != want {
			t.Errorf("escapeTildeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTildeSibling(t *testing.T) {
	// "~" typed in a directory that has "~backup": the home directory is not
	// the only thing that it can be, so it gets no "/".
	oldHome := userHomeDir
	defer func() { userHomeDir = oldHome }()
	home := t.TempDir()
	userHomeDir = func() (string, error) { return home, nil }

	cwd := t.TempDir()
	t.Chdir(cwd)
	info, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	listDir, name := findFileListTarget("~")
	if hasSiblingWithPrefix(listDir, name, info) {
		t.Error(`"~" with nothing around`)
	}
	if err := os.WriteFile(filepath.Join(cwd, "~backup"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !hasSiblingWithPrefix(listDir, name, info) {
		t.Error(`"~" with "~backup" around`)
	}
}

func TestTrimSeps(t *testing.T) {
	sep := string(filepath.Separator)
	for _, tc := range []struct{ in, want string }{
		{"a", "a"},
		{"a/", "a"},
		{"a" + sep, "a"},
		{"a/" + sep + "/", "a"},
		{"/", ""},
		{"~/", "~"},
		{"a/b" + sep, "a/b"},
	} {
		if got := trimSeps(tc.in); got != tc.want {
			t.Errorf("trimSeps(%q) = %q, want %q", tc.in, got, tc.want)
		}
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
