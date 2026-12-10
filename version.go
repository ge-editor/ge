package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// The version of ge: shown in the echo line at the start, and by
// `ge --version`.
const version = "v0.1.33"

// Set by the linker (see the Makefile):
//
//	-ldflags "-X 'main.buildTime=...' -X 'main.gitCommit=...'"
var (
	buildTime string
	gitCommit string
)

// ver is the one line of the version: "ge v0.1.28-dev - build TIME, commit
// HASH". Without -ldflags (a plain go build), the commit is the one that Go
// recorded in the binary (vcs.revision), when it was built in a git tree.
func ver() string {
	commit := gitCommit
	if commit == "" {
		commit = vcsRevision()
	}

	w := ""
	if buildTime != "" {
		w = fmt.Sprintf(" - build %s", buildTime)
	}
	if commit != "" {
		if w == "" {
			w = " -"
		} else {
			w += ","
		}
		w = fmt.Sprintf("%s commit %s", w, commit)
	}
	return "ge " + version + w
}

// versionText is what `ge --version` prints: the line of ver, then the Go
// that built it, the platform and the build tags (cts: tree-sitter, hunspell:
// spell check, git: git gutter).
func versionText() string {
	var b strings.Builder
	b.WriteString(ver())
	b.WriteString("\n")
	fmt.Fprintf(&b, "%s %s/%s", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	if tags := buildSetting("-tags"); tags != "" {
		fmt.Fprintf(&b, ", tags %s", tags)
	}
	b.WriteString("\n")
	return b.String()
}

// vcsRevision is the commit Go recorded in the binary (12 digits), with
// "-dirty" when the tree had changes; "" when there is none.
func vcsRevision() string {
	rev := buildSetting("vcs.revision")
	if rev == "" {
		return ""
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if buildSetting("vcs.modified") == "true" {
		rev += "-dirty"
	}
	return rev
}

// buildSetting is a setting of the build that Go recorded in the binary
// (debug.BuildInfo.Settings), or "".
func buildSetting(key string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}
