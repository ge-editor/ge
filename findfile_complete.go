package main

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
)

// userHomeDir is os.UserHomeDir; a variable so that the tests can set it.
var userHomeDir = os.UserHomeDir

// lookupUserHome returns the home directory of the user; a variable so that
// the tests can set it.
var lookupUserHome = func(name string) (string, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return "", err
	}

	return u.HomeDir, nil
}

// The answers of lookupUserHome by name, the failures too. The path is
// expanded for every key typed ("~a", "~al", "~ali" ...), and a lookup may be
// slow (a network directory), so each name is asked once.
var (
	userHomeCacheMu sync.Mutex
	userHomeCache   = map[string]string{} // "" for a name that has no home
)

func homeOfUser(name string) (string, bool) {
	userHomeCacheMu.Lock()
	defer userHomeCacheMu.Unlock()

	home, seen := userHomeCache[name]
	if !seen {
		var err error
		if home, err = lookupUserHome(name); err != nil {
			home = ""
		}

		userHomeCache[name] = home
	}

	return home, home != ""
}

// expandTilde turns the path typed in Find file into the path of the file
// system:
//
//	"~" and "~/x"          the home directory, and x in it
//	"~user" and "~user/x"  the home directory of the user, and x in it. A name
//	                       that is not a user ("~x" with no user x) is just a
//	                       name, so the files whose names begin with "~" can
//	                       be opened as they are
//	`\~x`                  "~x": the backslash says that the "~" is the first
//	                       letter of a name, even if there is a user x (a
//	                       directory "~" of the current directory: `\~/x`)
//
// Nothing else changes, so a trailing separator, which tells a directory, stays.
// The minibuffer keeps the text as it was typed; this is for the file system.
func expandTilde(path string) string {
	if strings.HasPrefix(path, `\~`) {
		return path[1:]
	}

	if !strings.HasPrefix(path, "~") {
		return path
	}

	// The name of the user: what is between "~" and the first separator.
	end := len(path)
	if i := strings.IndexAny(path, "/"+string(filepath.Separator)); i >= 0 {
		end = i
	}

	var home string

	if name := path[1:end]; name == "" {
		h, err := userHomeDir()
		if err != nil || h == "" {
			return path
		}

		home = h
	} else {
		h, ok := homeOfUser(name)
		if !ok {
			return path
		}

		home = h
	}

	return strings.TrimRight(home, "/"+string(filepath.Separator)) + path[end:]
}

// findFileInitial is the text that Find file starts with: the current
// directory, with the home directory written "~", and a separator at the end
// ("~/ge/"), so that what is typed next is a name in it.
func findFileInitial(cwd, home string) string {
	if cwd == "" {
		return ""
	}

	sep := string(filepath.Separator)

	dir := displayDir(cwd, home)
	if !strings.HasSuffix(dir, sep) {
		dir += sep
	}

	return dir
}

// hasSiblingWithPrefix reports whether the typed path of Find file (C-x C-f)
// is also the beginning of the name of another entry of its directory.
//
// Typing ".git" in a directory that has ".git/" and ".gitignore" must not add
// the "/" that turns ".git" into the directory: the user may want ".gitignore"
// (or ".github/"), and the "/" and the listing of the directory would take
// them away. The "/" is added only when the directory is the one thing that
// the typed name can be.
//
// "." and ".." are the beginning of names too: "." of the hidden entries
// (".git/" and ".gitignore"), ".." of a name like "..data" (Kubernetes
// mounts, "..foo" files). So "." and "dir/." (and ".." and "dir/..") are listed
// with them and get no "/" while there are any; with none, the directory is all
// that they can be. A path that ends with a separator is complete.
func hasSiblingWithPrefix(path string) bool {
	dir, base := filepath.Split(path)
	if base == "" {
		return false
	}
	if dir == "" {
		dir = "." // a name of the current directory ("." and ".." too)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if name := e.Name(); name != base && strings.HasPrefix(name, base) {
			return true
		}
	}
	return false
}
