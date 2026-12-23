package configsync

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	diffContextLines = 3
	maxMyersD        = 1024
)

type diffOp struct {
	kind byte // ' ', '-', '+'
	line string
	oldI int // 0-based index in oldLines (for ' ' and '-')
	newI int // 0-based index in newLines (for ' ' and '+')
}

// UnifiedDiff produces a unified diff between oldText and newText in memory with 3 lines of context.
func UnifiedDiff(oldText, newText, fromFile, toFile string) string {
	if oldText == newText {
		return ""
	}
	oldLines := splitLinesKeepNewline(oldText)
	newLines := splitLinesKeepNewline(newText)
	ops := computeEditOps(oldLines, newLines)

	var out strings.Builder
	out.WriteString("--- ")
	out.WriteString(fromFile)
	out.WriteByte('\n')
	out.WriteString("+++ ")
	out.WriteString(toFile)
	out.WriteByte('\n')

	for _, h := range groupHunks(ops, diffContextLines) {
		writeHunk(&out, ops[h.start:h.end], len(oldLines), len(newLines))
	}
	return out.String()
}

func splitLinesKeepNewline(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func computeEditOps(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	midOps := myersDiff(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix], prefix, prefix)
	ops := make([]diffOp, 0, prefix+len(midOps)+suffix)
	for i := range prefix {
		ops = append(ops, diffOp{kind: ' ', line: a[i], oldI: i, newI: i})
	}
	ops = append(ops, midOps...)
	oldTail := len(a) - suffix
	newTail := len(b) - suffix
	for i := range suffix {
		ops = append(ops, diffOp{kind: ' ', line: a[oldTail+i], oldI: oldTail + i, newI: newTail + i})
	}
	return ops
}

func myersStepChoice(prev []int, d, k, n, m int) (prevK, x int) {
	prevOff := d - 1
	downX := -1
	if k != d {
		if px := prev[prevOff+k+1]; px >= 0 && px-k <= m {
			downX = px
		}
	}
	rightX := -1
	if k != -d {
		if px := prev[prevOff+k-1]; px >= 0 && px+1 <= n {
			rightX = px + 1
		}
	}
	if downX >= rightX {
		return k + 1, downX
	}
	return k - 1, rightX
}

func myersStep(a, b []string, prev []int, d int) (cur []int, found bool) {
	n, m := len(a), len(b)
	cur = make([]int, 2*d+1)
	for i := range cur {
		cur[i] = -1
	}
	for k := -d; k <= d; k += 2 {
		_, x := myersStepChoice(prev, d, k, n, m)
		if x < 0 {
			continue
		}
		y := x - k
		for x < n && y < m && a[x] == b[y] {
			x++
			y++
		}
		cur[d+k] = x
		if x == n && y == m {
			return cur, true
		}
	}
	return cur, false
}

func coarseDiff(a, b []string, oldBase, newBase int) []diffOp {
	ops := make([]diffOp, 0, len(a)+len(b))
	for i, line := range a {
		ops = append(ops, diffOp{kind: '-', line: line, oldI: oldBase + i, newI: newBase})
	}
	for j, line := range b {
		ops = append(ops, diffOp{kind: '+', line: line, oldI: oldBase + len(a), newI: newBase + j})
	}
	return ops
}

func myersDiff(a, b []string, oldBase, newBase int) []diffOp {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return coarseDiff(a, b, oldBase, newBase)
	}

	maxD := n + m
	limit := min(maxD, maxMyersD)
	trace := make([][]int, 0, min(limit+1, 64))
	x0, y0 := 0, 0
	for x0 < n && y0 < m && a[x0] == b[y0] {
		x0++
		y0++
	}
	trace = append(trace, []int{x0})
	if x0 == n && y0 == m {
		return backtrackMyers(a, b, trace, oldBase, newBase)
	}

	found := false
	for d := 1; d <= limit; d++ {
		var cur []int
		cur, found = myersStep(a, b, trace[d-1], d)
		trace = append(trace, cur)
		if found {
			break
		}
	}
	if !found {
		return coarseDiff(a, b, oldBase, newBase)
	}
	return backtrackMyers(a, b, trace, oldBase, newBase)
}

func backtrackMyers(a, b []string, trace [][]int, oldBase, newBase int) []diffOp {
	x, y := len(a), len(b)
	var rev []diffOp
	for d := len(trace) - 1; d > 0; d-- {
		k := x - y
		prev := trace[d-1]
		prevK, _ := myersStepChoice(prev, d, k, len(a), len(b))
		prevX := prev[d-1+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, diffOp{kind: ' ', line: a[x], oldI: oldBase + x, newI: newBase + y})
		}
		if x == prevX {
			y--
			rev = append(rev, diffOp{kind: '+', line: b[y], oldI: oldBase + x, newI: newBase + y})
		} else {
			x--
			rev = append(rev, diffOp{kind: '-', line: a[x], oldI: oldBase + x, newI: newBase + y})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, diffOp{kind: ' ', line: a[x], oldI: oldBase + x, newI: newBase + y})
	}
	slices.Reverse(rev)
	return rev
}

type hunkSpan struct {
	start int
	end   int
}

func groupHunks(ops []diffOp, context int) []hunkSpan {
	var hunks []hunkSpan
	for i, op := range ops {
		if op.kind == ' ' {
			continue
		}
		start := max(0, i-context)
		end := min(len(ops), i+context+1)
		if len(hunks) > 0 && start <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = max(hunks[len(hunks)-1].end, end)
		} else {
			hunks = append(hunks, hunkSpan{start: start, end: end})
		}
	}
	return hunks
}

func formatHunkRange(start, count int) string {
	if count == 1 {
		return strconv.Itoa(start)
	}
	return fmt.Sprintf("%d,%d", start, count)
}

func writeHunk(out *strings.Builder, ops []diffOp, oldTotal, newTotal int) {
	oldStart, newStart := 0, 0
	oldCount, newCount := 0, 0
	for _, op := range ops {
		if op.kind == ' ' || op.kind == '-' {
			if oldCount == 0 {
				oldStart = op.oldI + 1
			}
			oldCount++
		}
		if op.kind == ' ' || op.kind == '+' {
			if newCount == 0 {
				newStart = op.newI + 1
			}
			newCount++
		}
	}
	if oldCount == 0 && oldTotal > 0 {
		oldStart = ops[0].oldI
	}
	if newCount == 0 && newTotal > 0 {
		newStart = ops[0].newI
	}
	fmt.Fprintf(out, "@@ -%s +%s @@\n", formatHunkRange(oldStart, oldCount), formatHunkRange(newStart, newCount))
	for _, op := range ops {
		out.WriteByte(op.kind)
		out.WriteString(op.line)
		if !strings.HasSuffix(op.line, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}
