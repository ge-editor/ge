// ge/lsp_file_diagnostics.go
//
// The diagnostics of the files that are not open in a buffer.
//
// A language server reports more files than ge has open: gopls analyzes
// whole packages and publishes the diagnostics of each of their files. The
// Managers hand those of the files not open to OnFileDiagnostics (positions
// converted against the file on disk); they are kept here, by file and by
// the Manager that reported them, for the explorer's |errors and |warnings.
// A file that is open in a buffer shows the diagnostics of the buffer
// instead (editorleaf/diagnostic), which follow the edits.
//
// The diagnostics of a Manager are dropped when it is shut down (workspace
// closed, lsp-restart, quit): see lspDropFileDiagnostics.
//
// Everything here runs on the UI goroutine; the mutex only guards against a
// misuse turning into a corrupted map.

package main

import (
	"sort"
	"sync"
	"sync/atomic"

	"github.com/ge-editor/language/lsp"
)

var lspFileDiags = struct {
	sync.Mutex
	// byPath: path of the file (absolute, clean) → key of lspManagers →
	// diagnostics, sorted by position.
	byPath map[string]map[string][]lsp.FileDiagnostic
}{byPath: map[string]map[string][]lsp.FileDiagnostic{}}

// lspFileDiagsVersion counts the changes of lspFileDiags (see
// diagnosticsVersion of the explorer).
var lspFileDiagsVersion atomic.Uint64

// lspSetFileDiagnostics replaces the diagnostics the Manager of key reported
// for path (nil clears them).
func lspSetFileDiagnostics(key, path string, items []lsp.FileDiagnostic) {
	path = cleanAbs(path)

	lspFileDiags.Lock()
	defer lspFileDiags.Unlock()

	byKey := lspFileDiags.byPath[path]
	if len(items) == 0 {
		if _, ok := byKey[key]; !ok {
			return
		}
		delete(byKey, key)
		if len(byKey) == 0 {
			delete(lspFileDiags.byPath, path)
		}
		lspFileDiagsVersion.Add(1)
		return
	}

	sorted := append([]lsp.FileDiagnostic(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].Start, sorted[j].Start
		if a.Row != b.Row {
			return a.Row < b.Row
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		return sorted[i].Severity < sorted[j].Severity
	})
	if byKey == nil {
		byKey = map[string][]lsp.FileDiagnostic{}
		lspFileDiags.byPath[path] = byKey
	}
	byKey[key] = sorted
	lspFileDiagsVersion.Add(1)
}

// lspDropFileDiagnostics forgets every diagnostic the Manager of key
// reported (it is being shut down).
func lspDropFileDiagnostics(key string) {
	lspFileDiags.Lock()
	defer lspFileDiags.Unlock()

	changed := false
	for path, byKey := range lspFileDiags.byPath {
		if _, ok := byKey[key]; !ok {
			continue
		}
		delete(byKey, key)
		if len(byKey) == 0 {
			delete(lspFileDiags.byPath, path)
		}
		changed = true
	}
	if changed {
		lspFileDiagsVersion.Add(1)
	}
}

// lspFileDiagnostics is the diagnostics of the files not open, by path. A
// file reported by several Managers (the same file in two workspaces) has
// those of one of them: they analyze the same text on disk.
func lspFileDiagnostics() map[string][]lsp.FileDiagnostic {
	lspFileDiags.Lock()
	defer lspFileDiags.Unlock()

	out := make(map[string][]lsp.FileDiagnostic, len(lspFileDiags.byPath))
	for path, byKey := range lspFileDiags.byPath {
		out[path] = firstByKey(byKey)
	}
	return out
}

// lspFileDiagnosticsOf is the diagnostics of the file path (absolute, clean)
// that is not open, as lspFileDiagnostics.
func lspFileDiagnosticsOf(path string) []lsp.FileDiagnostic {
	lspFileDiags.Lock()
	defer lspFileDiags.Unlock()
	return firstByKey(lspFileDiags.byPath[path])
}

// firstByKey is the list of the smallest key, so that the choice does not
// change from one call to the next.
func firstByKey(byKey map[string][]lsp.FileDiagnostic) []lsp.FileDiagnostic {
	first := ""
	var items []lsp.FileDiagnostic
	for k, v := range byKey {
		if items == nil || k < first {
			first, items = k, v
		}
	}
	return items
}
