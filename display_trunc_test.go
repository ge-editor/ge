package main

import "testing"

func TestTruncRight(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"short", 10, "short"},
		{"exactly10!", 10, "exactly10!"},
		{"a-very-long-name.go", 10, "a-very-..."},
		{"日本語のファイル名.txt", 11, "日本語の..."}, // 2 cells per character
		{"abcdef", 3, "..."},
		{"abcdef", 2, ".."},
		{"abcdef", 0, ""},
	}
	for _, c := range cases {
		got := truncRight(c.in, c.w)
		if got != c.want {
			t.Errorf("truncRight(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
		if textWidth(got) > c.w && c.w > 0 {
			t.Errorf("truncRight(%q, %d) = %q is %d cells wide", c.in, c.w, got, textWidth(got))
		}
	}
}

func TestTruncLeft(t *testing.T) {
	cases := []struct {
		in   string
		w    int
		want string
	}{
		{"~/go", 10, "~/go"},
		{"~/go/ge-dev/editorleaf/search", 14, "...leaf/search"},
		{"/日本語/ディレクトリ", 12, "...レクトリ"}, // 2 cells per character
		{"abcdef", 3, "..."},
		{"abcdef", 0, ""},
	}
	for _, c := range cases {
		got := truncLeft(c.in, c.w)
		if got != c.want {
			t.Errorf("truncLeft(%q, %d) = %q, want %q", c.in, c.w, got, c.want)
		}
		if c.w > 0 && textWidth(got) > c.w {
			t.Errorf("truncLeft(%q, %d) = %q is %d cells wide", c.in, c.w, got, textWidth(got))
		}
	}
}

func TestPadRight(t *testing.T) {
	if got := padRight("ab", 5); got != "ab   " {
		t.Errorf("got %q", got)
	}
	if got := padRight("日本", 6); got != "日本  " { // 4 cells + 2
		t.Errorf("got %q", got)
	}
	if got := padRight("toolong", 3); got != "toolong" {
		t.Errorf("got %q", got)
	}
}

func TestRecentLinesAlignsNames(t *testing.T) {
	lines := recentLines([]string{"/tmp/a.go", "/tmp/long-name.go"}, 60)
	want := []string{
		padRight("a.go", 12) + "  /tmp",
		"long-name.go" + "  /tmp",
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("lines[%d] = %q, want %q", i, lines[i], want[i])
		}
	}
}
