package sync

import (
	"fmt"
	"strings"
)

// UnifiedDiff produces a minimal unified diff between oldText and newText.
func UnifiedDiff(oldText, newText, fromFile, toFile string) string {
	if oldText == newText {
		return ""
	}
	a := splitKeepEnds(oldText)
	b := splitKeepEnds(newText)
	ops := diffOps(a, b)
	if len(ops) == 0 {
		return ""
	}
	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", fromFile, toFile)
	const ctxLines = 3
	// Group changed indices into hunks with ctxLines surrounding context.
	type hunk struct{ start, end int }
	var hunks []hunk
	for i, op := range ops {
		if op.kind == '=' {
			continue
		}
		s := max(0, i-ctxLines)
		e := min(len(ops), i+ctxLines+1)
		if len(hunks) > 0 && s <= hunks[len(hunks)-1].end {
			hunks[len(hunks)-1].end = e
		} else {
			hunks = append(hunks, hunk{s, e})
		}
	}
	for _, h := range hunks {
		aStart, bStart := ops[h.start].aIdx+1, ops[h.start].bIdx+1
		aCount, bCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			if op.kind != '+' {
				aCount++
			}
			if op.kind != '-' {
				bCount++
			}
		}
		if aCount == 0 {
			aStart--
		}
		if bCount == 0 {
			bStart--
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", aStart, aCount, bStart, bCount)
		for _, op := range ops[h.start:h.end] {
			prefix := op.kind
			if prefix == '=' {
				prefix = ' '
			}
			out.WriteByte(prefix)
			out.WriteString(op.line)
			if !strings.HasSuffix(op.line, "\n") {
				out.WriteByte('\n')
			}
		}
	}
	return out.String()
}

type diffOp struct {
	kind       byte
	line       string
	aIdx, bIdx int
}

func splitKeepEnds(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	for i := range len(s) {
		if s[i] == '\n' {
			out = append(out, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func diffOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	// Fast prefix/suffix trim keeps diffs linear on large mostly-identical files.
	pre := 0
	for pre < n && pre < m && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && a[n-1-suf] == b[m-1-suf] {
		suf++
	}
	midA := a[pre : n-suf]
	midB := b[pre : m-suf]

	var ops []diffOp
	for i := range pre {
		ops = append(ops, diffOp{kind: '=', line: a[i], aIdx: i, bIdx: i})
	}
	if len(midA) > 0 || len(midB) > 0 {
		// LCS DP on the changed middle window (bounded configs are small).
		ma, mb := len(midA), len(midB)
		if ma*mb > 250_000 {
			for i, line := range midA {
				ops = append(ops, diffOp{kind: '-', line: line, aIdx: pre + i, bIdx: pre})
			}
			for j, line := range midB {
				ops = append(ops, diffOp{kind: '+', line: line, aIdx: pre + ma, bIdx: pre + j})
			}
		} else {
			dp := make([][]int, ma+1)
			for i := range dp {
				dp[i] = make([]int, mb+1)
			}
			for i := ma - 1; i >= 0; i-- {
				for j := mb - 1; j >= 0; j-- {
					if midA[i] == midB[j] {
						dp[i][j] = dp[i+1][j+1] + 1
					} else {
						dp[i][j] = max(dp[i+1][j], dp[i][j+1])
					}
				}
			}
			i, j := 0, 0
			for i < ma && j < mb {
				if midA[i] == midB[j] {
					ops = append(ops, diffOp{kind: '=', line: midA[i], aIdx: pre + i, bIdx: pre + j})
					i++
					j++
				} else if dp[i+1][j] >= dp[i][j+1] {
					ops = append(ops, diffOp{kind: '-', line: midA[i], aIdx: pre + i, bIdx: pre + j})
					i++
				} else {
					ops = append(ops, diffOp{kind: '+', line: midB[j], aIdx: pre + i, bIdx: pre + j})
					j++
				}
			}
			for i < ma {
				ops = append(ops, diffOp{kind: '-', line: midA[i], aIdx: pre + i, bIdx: pre + j})
				i++
			}
			for j < mb {
				ops = append(ops, diffOp{kind: '+', line: midB[j], aIdx: pre + i, bIdx: pre + j})
				j++
			}
		}
	}
	for k := range suf {
		ai := n - suf + k
		bi := m - suf + k
		ops = append(ops, diffOp{kind: '=', line: a[ai], aIdx: ai, bIdx: bi})
	}
	return ops
}
