// ge/explorer_attrs.go
//
// The attributes of the filter of the explorer's Files mode that come from
// the editor (see explorerleaf.RegisterFileAttr):
//
//	|open     |o  files open in a buffer
//	|dirty    |d  files whose buffer has changes that are not saved
//	|marked       files with a Mark (of any workspace)
//	|errors   |e  files with an error of the language server
//	|warnings |w  files with a warning (or an error)
//
// A file open in a buffer has the diagnostics of the buffer (they follow the
// edits); a file that is not open has those the server published for it
// anyway (gopls reports every file of the packages it analyzes; see
// lsp_file_diagnostics.go). Under each file |errors and |warnings list its
// diagnostics (the line and its code; Enter opens the place, the message is
// in the echo line): see diagnosticRows.

package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/ge-editor/editorleaf"
	"github.com/ge-editor/editorleaf/diagnostic"
	"github.com/ge-editor/editorleaf/editbuffer"
	"github.com/ge-editor/editorleaf/mark"
	"github.com/ge-editor/explorerleaf"
	"github.com/ge-editor/gecore/marks"
	"github.com/ge-editor/language/lsp"
)

func init() {
	explorerleaf.RegisterFileAttr("open", "open in a buffer", func(path string) bool {
		return openBufferOf(path) != nil
	}, "o")
	explorerleaf.RegisterFileAttr("dirty", "unsaved changes", func(path string) bool {
		eb := openBufferOf(path)
		return eb != nil && eb.IsDirtyFlag()
	}, "d")
	explorerleaf.RegisterFileAttr("marked", "has a Mark", func(path string) bool {
		return markedPaths()[path]
	})
	explorerleaf.RegisterFileAttr("errors", "an error of the language server", func(path string) bool {
		return hasDiagnostic(path, diagnostic.Error)
	}, "e")
	explorerleaf.RegisterFileAttr("warnings", "a warning or error of the language server", func(path string) bool {
		return hasDiagnostic(path, diagnostic.Warning)
	}, "w")
	explorerleaf.RegisterFileAttrChildren("errors", func() map[string][]explorerleaf.AttrChild {
		return diagnosticRows(diagnostic.Error)
	}, diagnosticsVersion)
	explorerleaf.RegisterFileAttrChildren("warnings", func() map[string][]explorerleaf.AttrChild {
		return diagnosticRows(diagnostic.Warning)
	}, diagnosticsVersion)
}

// diagnosticsVersion changes whenever the diagnostics of a buffer or of a
// file not open change (both counters only grow).
func diagnosticsVersion() uint64 {
	return diagnostic.Version() + lspFileDiagsVersion.Load()
}

// diagnosticRows are the rows under the files of |errors (max Error) and
// |warnings (max Warning): the diagnostics of severity max or a more severe
// one of every open buffer and of every file not open, by the path of the
// file (absolute and clean, as the explorer lists it), in the order of their
// positions.
func diagnosticRows(max diagnostic.Severity) map[string][]explorerleaf.AttrChild {
	out := map[string][]explorerleaf.AttrChild{}
	open := map[string]bool{}
	if editorleaf.BufferSets != nil {
		for _, bs := range *editorleaf.BufferSets {
			if p := bs.EditBuffer.GetPath(); p != "" {
				open[cleanAbs(p)] = true
			}
		}
	}
	for path, items := range lspFileDiagnostics() {
		if open[path] {
			continue // the buffer's diagnostics, below
		}
		if rows := fileDiagnosticRows(items, max); len(rows) > 0 {
			out[path] = rows
		}
	}
	if editorleaf.BufferSets == nil {
		return out
	}
	for _, bs := range *editorleaf.BufferSets {
		eb := bs.EditBuffer
		p := eb.GetPath()
		if p == "" {
			continue
		}
		var rows []explorerleaf.AttrChild
		same := map[string]int{} // the Key does not use the line, which moves
		for _, it := range diagnostic.Items(eb) {
			if it.Severity < diagnostic.Error || it.Severity > max {
				continue
			}
			msg := diagnosticMessage(it)
			key := fmt.Sprintf("%d:%s", it.Severity, msg)
			same[key]++
			text := ""
			if r := eb.Rows().Row(it.Start.RowIndex); r != nil {
				text = string(r.Bytes())
			}
			badge, color := diagnosticBadge(it.Severity)
			rows = append(rows, explorerleaf.AttrChild{
				Key:        fmt.Sprintf("%s#%d", key, same[key]),
				Line:       it.Start.RowIndex + 1,
				Col:        it.Start.ColIndex + 1,
				Text:       text,
				Message:    msg,
				Badge:      badge,
				BadgeColor: color,
			})
		}
		if len(rows) > 0 {
			path := cleanAbs(p)
			out[path] = append(out[path], rows...)
		}
	}
	return out
}

// fileDiagnosticRows are the rows of the diagnostics of a file not open
// (items sorted by position), as diagnosticRows makes them for a buffer.
func fileDiagnosticRows(items []lsp.FileDiagnostic, max diagnostic.Severity) []explorerleaf.AttrChild {
	var rows []explorerleaf.AttrChild
	same := map[string]int{}
	for _, d := range items {
		sev := diagnostic.Severity(d.Severity)
		if sev < diagnostic.Error || sev > max {
			continue
		}
		msg := diagnosticMessage(diagnostic.Item{Severity: sev, Message: d.Message, Source: d.Source, Code: d.Code})
		key := fmt.Sprintf("%d:%s", sev, msg)
		same[key]++
		badge, color := diagnosticBadge(sev)
		rows = append(rows, explorerleaf.AttrChild{
			Key:        fmt.Sprintf("%s#%d", key, same[key]),
			Line:       d.Start.Row + 1,
			Col:        d.Start.Col + 1,
			Text:       d.Text,
			Message:    msg,
			Badge:      badge,
			BadgeColor: color,
		})
	}
	return rows
}

// diagnosticMessage is the text of it for the echo line, on one line:
// "error: undefined: foo [compiler] (UndeclaredName)".
func diagnosticMessage(it diagnostic.Item) string {
	label := "warning"
	if it.Severity == diagnostic.Error {
		label = "error"
	}
	s := label + ": " + strings.Join(strings.Fields(it.Message), " ")
	if it.Source != "" {
		s += " [" + it.Source + "]"
	}
	if it.Code != "" {
		s += " (" + it.Code + ")"
	}
	return s
}

// diagnosticBadge is the mark of a row of severity s, in the colors of the
// diagnostic spans of the editor.
func diagnosticBadge(s diagnostic.Severity) (string, tcell.Color) {
	if s == diagnostic.Error {
		return "E", tcell.NewRGBColor(255, 120, 120)
	}
	return "W", tcell.NewRGBColor(235, 195, 80)
}

// hasDiagnostic reports whether the file path has a diagnostic of severity
// max or a more severe one (Error is 1): its buffer's if it is open, else
// one the language server reported for the file.
func hasDiagnostic(path string, max diagnostic.Severity) bool {
	eb := openBufferOf(path)
	if eb == nil {
		for _, d := range lspFileDiagnosticsOf(path) {
			if s := diagnostic.Severity(d.Severity); s >= diagnostic.Error && s <= max {
				return true
			}
		}
		return false
	}
	for _, it := range diagnostic.Items(eb) {
		if it.Severity >= diagnostic.Error && it.Severity <= max {
			return true
		}
	}
	return false
}

// markedCache is the set of the files of the marks, as of the version of
// the marks it was made for (it is asked for every row).
var markedCache struct {
	version uint64
	valid   bool
	paths   map[string]bool
}

// markedPaths is the set of the files that have a Mark (absolute, clean).
func markedPaths() map[string]bool {
	if marks.Marks == nil {
		return nil
	}
	v := marks.Marks.Version()
	if markedCache.valid && markedCache.version == v {
		return markedCache.paths
	}
	paths := map[string]bool{}
	for _, m := range marks.Marks.Items() {
		if p := markFilePath(m); p != "" {
			paths[cleanAbs(p)] = true
		}
	}
	markedCache.version, markedCache.valid, markedCache.paths = v, true, paths
	return paths
}

// markFilePath is the file of a mark of the editor, or "".
func markFilePath(m marks.Mark) string {
	switch v := m.(type) {
	case *mark.Mark:
		if v.ExtraData != nil {
			return v.FilePath
		}
	case *marks.StoredMark:
		var extra mark.ExtraData
		if json.Unmarshal(v.ExtraData, &extra) == nil {
			return extra.FilePath
		}
	}
	return ""
}

// cleanAbs is path absolute and clean, as the explorer lists the files.
func cleanAbs(p string) string {
	if !filepath.IsAbs(p) {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
	}
	return filepath.Clean(p)
}

// openBufferOf is the buffer of path (absolute and clean, as the explorer
// lists it), or nil. It compares the paths as strings: it is asked for every
// row of the list, and a stat per buffer and row would be too slow.
func openBufferOf(path string) *editbuffer.EditBuffer {
	if editorleaf.BufferSets == nil {
		return nil
	}
	for _, bs := range *editorleaf.BufferSets {
		p := bs.EditBuffer.GetPath()
		if p != "" && cleanAbs(p) == path {
			return bs.EditBuffer
		}
	}
	return nil
}
