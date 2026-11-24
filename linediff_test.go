package main

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, " ")
}

func TestDiffLines(t *testing.T) {
	cases := []struct {
		name, a, b string
		want       []lineHunk
	}{
		{"same", "a b c", "a b c", nil},
		{"both empty", "", "", nil},
		{"added at the end", "a b", "a b c d", []lineHunk{{2, 0, 2, 2}}},
		{"added at the start", "c", "a b c", []lineHunk{{0, 0, 0, 2}}},
		{"added in the middle", "a d", "a b c d", []lineHunk{{1, 0, 1, 2}}},
		{"deleted", "a b c d", "a d", []lineHunk{{1, 2, 1, 0}}},
		{"deleted all", "a b", "", []lineHunk{{0, 2, 0, 0}}},
		{"all new", "", "a b", []lineHunk{{0, 0, 0, 2}}},
		{"changed", "a b c", "a X c", []lineHunk{{1, 1, 1, 1}}},
		{"changed and more", "a b c", "a X Y c", []lineHunk{{1, 1, 1, 2}}},
		{"two places", "a b c d e", "a X c d Y e", []lineHunk{{1, 1, 1, 1}, {4, 0, 4, 1}}},
	}
	for _, c := range cases {
		got := diffLines(lines(c.a), lines(c.b))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: diffLines(%q, %q) = %v, want %v", c.name, c.a, c.b, got, c.want)
		}
	}
}

// lcsLen is the length of the longest common subsequence.
func lcsLen(a, b []string) int {
	t := make([][]int, len(a)+1)
	for i := range t {
		t[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	return t[0][0]
}

// The hunks turn a into b, do not overlap, and are the fewest edits.
func TestDiffLinesRandom(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	gen := func() []string {
		s := make([]string, rnd.Intn(14))
		for i := range s {
			s[i] = string(rune('a' + rnd.Intn(3)))
		}
		return s
	}
	for n := 0; n < 3000; n++ {
		a, b := gen(), gen()
		hunks := diffLines(a, b)

		var got []string
		oi, ni, edits := 0, 0, 0
		for _, h := range hunks {
			if h.oldStart < oi || h.newStart < ni || (h.oldCount == 0 && h.newCount == 0) {
				t.Fatalf("%v -> %v: bad hunk order %v", a, b, hunks)
			}
			// Lines between the hunks are the same in both.
			if !reflect.DeepEqual(a[oi:h.oldStart], b[ni:h.newStart]) {
				t.Fatalf("%v -> %v: the lines before %v differ", a, b, h)
			}
			got = append(got, a[oi:h.oldStart]...)
			got = append(got, b[h.newStart:h.newStart+h.newCount]...)
			oi, ni = h.oldStart+h.oldCount, h.newStart+h.newCount
			edits += h.oldCount + h.newCount
		}
		got = append(got, a[oi:]...)
		if !reflect.DeepEqual(got, b) && !(len(got) == 0 && len(b) == 0) {
			t.Fatalf("%v -> %v: the hunks %v give %v", a, b, hunks, got)
		}
		if want := len(a) + len(b) - 2*lcsLen(a, b); edits != want {
			t.Fatalf("%v -> %v: %d edits with %v, the fewest are %d", a, b, edits, hunks, want)
		}
	}
}

// Texts that differ in more places than the limit give one hunk.
func TestDiffLinesTooManyEdits(t *testing.T) {
	var a, b []string
	for i := 0; i < maxDiffEdits; i++ {
		a = append(a, "a")
		b = append(b, "b")
	}
	a = append([]string{"first"}, append(a, "last")...)
	b = append([]string{"first"}, append(b, "last")...)
	got := diffLines(a, b)
	want := []lineHunk{{1, maxDiffEdits, 1, maxDiffEdits}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
