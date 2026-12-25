package configsync

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	diffContextLines = 3
	maxLCSCells      = 250_000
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

	midOps := lcsDiff(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix], prefix, prefix)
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

// lcsDiff uses suffix DP with delete-first tie-breaking to match GNU diff -u on small configs.
func lcsDiff(a, b []string, oldBase, newBase int) []diffOp {
	n, m := len(a), len(b)
	if n == 0 || m == 0 || int64(n)*int64(m) > maxLCSCells {
		return coarseDiff(a, b, oldBase, newBase)
	}
	stride := m + 1
	dp := make([]int32, (n+1)*stride)
	for i := n - 1; i >= 0; i-- {
		row, next := i*stride, (i+1)*stride
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[row+j] = dp[next+j+1] + 1
			} else {
				dp[row+j] = max(dp[next+j], dp[row+j+1])
			}
		}
	}
	ops := make([]diffOp, 0, n+m)
	for i, j := 0, 0; i < n || j < m; {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, diffOp{kind: ' ', line: a[i], oldI: oldBase + i, newI: newBase + j})
			i++
			j++
		case i < n && (j == m || dp[(i+1)*stride+j] >= dp[i*stride+j+1]):
			ops = append(ops, diffOp{kind: '-', line: a[i], oldI: oldBase + i, newI: newBase + j})
			i++
		default:
			ops = append(ops, diffOp{kind: '+', line: b[j], oldI: oldBase + i, newI: newBase + j})
			j++
		}
	}
	return ops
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
