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

	return strings.TrimRight(home, sepCutset) + path[end:]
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

// sepCutset is the separators that end a path: "/", and on Windows `\` too.
var sepCutset = func() string {
	if filepath.Separator == '/' {
		return "/"
	}
	return "/" + string(filepath.Separator)
}()

// trimSeps removes the separators at the end of path: "/", and on Windows
// `\` as well, since both can be typed there.
func trimSeps(path string) string {
	return strings.TrimRight(path, sepCutset)
}

// isTildeName reports whether the typed path is "~" or "~user" alone, with no
// separator after it: the beginning of the name of a home directory, or of a
// name of the current directory that begins with "~" ("~backup" when there is
// no user backup).
func isTildeName(path string) bool {
	return strings.HasPrefix(path, "~") && !strings.ContainsAny(path, "/"+string(filepath.Separator))
}

// escapeTildeName writes the name of an entry of the current directory so
// that expandTilde leaves it as it is: "~alice" is `\~alice` when there is a
// user alice, so that the entry is opened and not the home directory.
func escapeTildeName(name string) string {
	if strings.HasPrefix(name, "~") && expandTilde(name) != name {
		return `\` + name
	}
	return name
}

// findFileListTarget returns the directory whose entries Find file (C-x C-f)
// lists for the typed path, and the name typed in it, which narrows the list.
//
// The directory is the part of the path before the last separator, as it is
// typed: it is not cleaned, so "link/../" is the parent of the directory that
// link points to, as the file system has it (filepath.Dir would make it the
// directory that has link). "~" and "~user" alone are names of the current
// directory (the entries "~backup" ...); the users are not listed.
func findFileListTarget(path string) (dir, name string) {
	if isTildeName(path) {
		return ".", path
	}
	dir, name = filepath.Split(expandTilde(path))
	if dir == "" {
		dir = "." // a name of the current directory ("." and ".." too)
	}
	return dir, name
}

// hasSiblingWithPrefix reports whether name, typed in Find file (C-x C-f) and
// found in dir (see findFileListTarget), is also the beginning of the name of
// another entry of dir. target is what the typed path is (os.Stat).
//
// Typing ".git" in a directory that has ".git/" and ".gitignore" must not add
// the "/" that turns ".git" into the directory: the user may want ".gitignore"
// (or ".github/"), and the "/" and the listing of the directory would take
// them away. The "/" is added only when the directory is the one thing that
// the typed name can be.
//
// The names are compared without regard to case, as the list is narrowed
// (quickOpenMatchRank): "ge" with "ge/" and "GE.md" around is not complete. On
// a file system that ignores case, the entry that is the target itself ("ge"
// typed as "Ge") is not another one (os.SameFile).
//
// "." is never complete: ".." is always next to it, though os.ReadDir lists
// neither. ".." is the beginning of names like "..data" (Kubernetes mounts,
// "..foo" files), so it is listed with them while there are any; with none,
// the directory is all that it can be. A path that ends with a separator is
// complete.
func hasSiblingWithPrefix(dir, name string, target os.FileInfo) bool {
	if name == "" {
		return false
	}
	if name == "." {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	lower := strings.ToLower(name)
	for _, e := range entries {
		n := e.Name()
		if n == name || !strings.HasPrefix(strings.ToLower(n), lower) {
			continue
		}
		if target != nil {
			if info, err := os.Stat(filepath.Join(dir, n)); err == nil && os.SameFile(info, target) {
				continue
			}
		}
		return true
	}
	return false
}
