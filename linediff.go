package main

// A line diff, for the marks of the lines that changed since a git commit
// (git_gutter.go). It is here without the git build tag so that it is built
// and tested always.

// lineHunk is one place where two lists of lines differ: the oldCount lines
// from oldStart of the old text are the newCount lines from newStart of the
// new text. oldCount 0 is lines that were added, newCount 0 lines that were
// deleted (newStart is where they were), otherwise lines that were changed.
type lineHunk struct {
	oldStart, oldCount int
	newStart, newCount int
}

// maxDiffEdits bounds the work of diffLines: when two texts differ by more
// than this many lines, the middle of them is one hunk.
const maxDiffEdits = 1000

// diffLines returns the hunks that turn the lines a into the lines b, in
// order. It is the shortest edit script (Myers' algorithm); the common lines
// at the start and the end are cut off first, which is most of the work.
func diffLines(a, b []string) []lineHunk {
	// Cut the common start and end.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]

	if len(ma) == 0 && len(mb) == 0 {
		return nil
	}
	if len(ma) == 0 || len(mb) == 0 {
		return []lineHunk{{pre, len(ma), pre, len(mb)}}
	}

	del, ins, ok := myersEdits(ma, mb, maxDiffEdits)
	if !ok {
		return []lineHunk{{pre, len(ma), pre, len(mb)}}
	}

	var hunks []lineHunk
	i, j := 0, 0
	for i < len(ma) || j < len(mb) {
		if i < len(ma) && j < len(mb) && !del[i] && !ins[j] {
			i, j = i+1, j+1
			continue
		}
		si, sj := i, j
		for (i < len(ma) && del[i]) || (j < len(mb) && ins[j]) {
			if i < len(ma) && del[i] {
				i++
			}
			if j < len(mb) && ins[j] {
				j++
			}
		}
		if i == si && j == sj {
			break // not a script of edits: cannot happen
		}
		hunks = append(hunks, lineHunk{pre + si, i - si, pre + sj, j - sj})
	}
	return hunks
}

// myersEdits finds the shortest edit script from a to b with at most maxD
// edits. del[i] tells that a[i] is deleted, ins[j] that b[j] is inserted; the
// other lines are the same lines in the same order. ok is false if there is
// no script with so few edits.
func myersEdits(a, b []string, maxD int) (del, ins []bool, ok bool) {
	n, m := len(a), len(b)
	limit := n + m
	if maxD < limit {
		limit = maxD
	}
	off := limit + 1
	v := make([]int, 2*limit+3)
	var trace [][]int // trace[d]: v before round d, for k = -d..d

	found := -1
rounds:
	for d := 0; d <= limit; d++ {
		trace = append(trace, append([]int(nil), v[off-d:off+d+1]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break rounds
			}
		}
	}
	if found < 0 {
		return nil, nil, false
	}

	del = make([]bool, n)
	ins = make([]bool, m)
	x, y := n, m
	for d := found; d > 0; d-- {
		vd := trace[d] // vd[k+d] is v[k]
		k := x - y
		var prevK int
		if k == -d || (k != d && vd[k-1+d] < vd[k+1+d]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vd[prevK+d]
		prevY := prevX - prevK
		// The edit goes from (prevX, prevY) and is followed by a diagonal.
		if prevK == k+1 { // down: a line of b is inserted
			ins[prevY] = true
			x, y = prevX, prevY
		} else { // right: a line of a is deleted
			del[prevX] = true
			x, y = prevX, prevY
		}
	}
	return del, ins, true
}
