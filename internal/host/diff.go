package host

import (
	"fmt"
	"slices"
	"strings"
)

const (
	diffContext = 3    // the kept lines around a change that its hunk shows
	diffLimit   = 2000 // the changed lines after which diffLines looks no further
)

// textDiff is the change from before to after as Action.Diff holds it, for a
// CLI that does not give it.
func textDiff(before, after string) string {
	switch "" {
	case before:
		return signed("+", after)
	case after:
		return signed("-", before)
	}
	lines := diffLines(slices.Collect(strings.Lines(before)), slices.Collect(strings.Lines(after)))
	var out strings.Builder
	was, is := 1, 1 // the numbers of lines[0] in before and in after
	for len(lines) > 0 {
		kept, hunk := nextHunk(lines)
		was, is = was+kept, is+kept
		added, deleted := signs(hunk, '+'), signs(hunk, '-')
		if len(hunk) > 0 {
			fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n%s\n", was, len(hunk)-added, is, len(hunk)-deleted, strings.Join(hunk, "\n"))
		}
		was, is = was+len(hunk)-added, is+len(hunk)-deleted
		lines = lines[kept+len(hunk):]
	}
	return out.String()
}

// nextHunk is the first hunk of lines and the number of kept lines before it.
func nextHunk(lines []string) (kept int, hunk []string) {
	shown := func(i int) bool {
		near := lines[max(0, i-diffContext):min(len(lines), i+diffContext+1)]
		return signs(near, ' ') < len(near)
	}
	for kept < len(lines) && !shown(kept) {
		kept++
	}
	end := kept
	for end < len(lines) && shown(end) {
		end++
	}
	return kept, lines[kept:end]
}

func signs(lines []string, sign byte) int {
	n := 0
	for _, line := range lines {
		if line[0] == sign {
			n++
		}
	}
	return n
}

// diffLines is the shortest way from the lines a to the lines b (Myers, "An
// O(ND) Difference Algorithm and Its Variations"): every line without its end,
// after " " when it is kept, "-" when it goes and "+" when it comes. Texts
// that differ in more than diffLimit lines are told as replaced.
func diffLines(a, b []string) []string {
	// rows[d+1][i] is how far in a one gets with d changed lines, i of them
	// taken out: that is on the diagonal 2*i-d, where that much more of a than
	// of b is behind. rows[0] stands for the start.
	rows := [][]int{{0}}
	for d := range diffLimit + 1 {
		row := make([]int, d+1)
		for i := range row {
			x, _ := diffStep(rows[d], i)
			x += sameLines(a, b, x, x-2*i+d)
			if x == len(a) && x-2*i+d == len(b) {
				return diffWay(a, b, rows, i)
			}
			row[i] = x
		}
		rows = append(rows, row)
	}
	return append(signLines("-", a), signLines("+", b)...)
}

// diffStep is where place i of a row begins: after a line of b came in, or
// after one of a went, whichever gets further from the row before.
func diffStep(prev []int, i int) (x int, came bool) {
	if i == 0 || i < len(prev) && prev[i-1] < prev[i] {
		return prev[i], true
	}
	return prev[i-1] + 1, false
}

// sameLines counts the lines that are the same in a from x on and in b from y on.
func sameLines(a, b []string, x, y int) int {
	n := 0
	for x+n < len(a) && y+n < len(b) && a[x+n] == b[y+n] {
		n++
	}
	return n
}

// diffWay follows rows back from place i after the last of them, the end of
// both texts, to their start.
func diffWay(a, b []string, rows [][]int, i int) []string {
	var way []string
	x, y := len(a), len(b)
	for d := len(rows) - 1; ; d-- {
		from, came := diffStep(rows[d], i)
		kept := signLines(" ", a[from:x])
		slices.Reverse(kept)
		way = append(way, kept...)
		x, y = from, y-len(kept)
		switch {
		case d == 0:
			slices.Reverse(way)
			return way
		case came:
			y--
			way = append(way, signLines("+", b[y:y+1])...)
		default:
			x, i = x-1, i-1
			way = append(way, signLines("-", a[x:x+1])...)
		}
	}
}

func signLines(sign string, lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, sign+strings.TrimSuffix(line, "\n"))
	}
	return out
}
