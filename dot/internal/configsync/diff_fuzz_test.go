package configsync_test

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/configsync"
)

type parsedHunk struct {
	oldStart int
	oldCount int
	newStart int
	newCount int
	ops      []parsedOp
}

type parsedOp struct {
	kind byte // ' ', '-', '+'
	text string
}

func parseHunkRange(spec string) (start, count int, err error) {
	s, c, hasComma := strings.Cut(spec, ",")
	start, err = strconv.Atoi(s)
	if err != nil {
		return 0, 0, fmt.Errorf("parse start %q: %w", spec, err)
	}
	if !hasComma {
		return start, 1, nil
	}
	count, err = strconv.Atoi(c)
	if err != nil {
		return 0, 0, fmt.Errorf("parse count %q: %w", spec, err)
	}
	return start, count, nil
}

func parseHunkHeader(line string) (parsedHunk, error) {
	inner, ok := strings.CutPrefix(line, "@@ ")
	if !ok {
		return parsedHunk{}, fmt.Errorf("missing hunk prefix: %q", line)
	}
	inner, ok = strings.CutSuffix(inner, " @@")
	if !ok {
		return parsedHunk{}, fmt.Errorf("missing hunk suffix: %q", line)
	}
	oldPart, newPart, ok := strings.Cut(inner, " ")
	if !ok || !strings.HasPrefix(oldPart, "-") || !strings.HasPrefix(newPart, "+") {
		return parsedHunk{}, fmt.Errorf("bad hunk header: %q", line)
	}
	oldStart, oldCount, err := parseHunkRange(oldPart[1:])
	if err != nil {
		return parsedHunk{}, err
	}
	newStart, newCount, err := parseHunkRange(newPart[1:])
	if err != nil {
		return parsedHunk{}, err
	}
	return parsedHunk{
		oldStart: oldStart,
		oldCount: oldCount,
		newStart: newStart,
		newCount: newCount,
	}, nil
}

func parseUnifiedDiff(diff, fromFile, toFile string) ([]parsedHunk, error) {
	if diff == "" {
		return nil, nil
	}
	rawLines := strings.SplitAfter(diff, "\n")
	if rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	if len(rawLines) < 3 {
		return nil, fmt.Errorf("truncated diff: %q", diff)
	}
	if rawLines[0] != "--- "+fromFile+"\n" || rawLines[1] != "+++ "+toFile+"\n" {
		return nil, fmt.Errorf("unexpected file headers: %q %q", rawLines[0], rawLines[1])
	}

	var hunks []parsedHunk
	var cur *parsedHunk
	for _, raw := range rawLines[2:] {
		if !strings.HasSuffix(raw, "\n") {
			return nil, fmt.Errorf("diff line missing trailing newline: %q", raw)
		}
		line := raw[:len(raw)-1]
		switch {
		case strings.HasPrefix(line, "@@ "):
			h, err := parseHunkHeader(line)
			if err != nil {
				return nil, err
			}
			hunks = append(hunks, h)
			cur = &hunks[len(hunks)-1]
		case line == `\ No newline at end of file`:
			if cur == nil || len(cur.ops) == 0 {
				return nil, errors.New("stray no-newline marker")
			}
			last := &cur.ops[len(cur.ops)-1]
			last.text = strings.TrimSuffix(last.text, "\n")
		case cur == nil || line == "":
			return nil, fmt.Errorf("unexpected diff body line: %q", raw)
		case line[0] == ' ' || line[0] == '-' || line[0] == '+':
			cur.ops = append(cur.ops, parsedOp{kind: line[0], text: raw[1:]})
		default:
			return nil, fmt.Errorf("unknown diff op %q", raw)
		}
	}
	return hunks, nil
}

func splitDocLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func applyHunks(src string, hunks []parsedHunk, reverse bool) (string, error) {
	srcLines := splitDocLines(src)
	var out []string
	cursor := 0
	for i, h := range hunks {
		oldStart, oldCount, newCount := h.oldStart, h.oldCount, h.newCount
		if reverse {
			oldStart, oldCount, newCount = h.newStart, h.newCount, h.oldCount
		}
		pos := oldStart
		if oldCount > 0 {
			pos = oldStart - 1
		}
		if pos < cursor || pos > len(srcLines) {
			return "", fmt.Errorf("hunk %d start out of range: pos=%d cursor=%d len=%d", i, pos, cursor, len(srcLines))
		}
		out = append(out, srcLines[cursor:pos]...)
		cursor = pos

		seenOld, seenNew := 0, 0
		for _, op := range h.ops {
			kind := op.kind
			if reverse {
				switch kind {
				case '-':
					kind = '+'
				case '+':
					kind = '-'
				}
			}
			switch kind {
			case ' ':
				if cursor >= len(srcLines) || srcLines[cursor] != op.text {
					return "", fmt.Errorf("hunk %d context mismatch at %d", i, cursor)
				}
				out = append(out, op.text)
				cursor++
				seenOld++
				seenNew++
			case '-':
				if cursor >= len(srcLines) || srcLines[cursor] != op.text {
					return "", fmt.Errorf("hunk %d delete mismatch at %d", i, cursor)
				}
				cursor++
				seenOld++
			case '+':
				out = append(out, op.text)
				seenNew++
			}
		}
		if seenOld != oldCount || seenNew != newCount {
			return "", fmt.Errorf("hunk %d counts (%d,%d) != header (%d,%d)", i, seenOld, seenNew, oldCount, newCount)
		}
	}
	out = append(out, srcLines[cursor:]...)
	return strings.Join(out, ""), nil
}

var diffAlphabet = []string{
	"a",
	"b",
	"c",
	"d",
	"",
	"+plus",
	"-minus",
	"@@ -1 +1 @@",
	`\ No newline at end of file`,
}

// decodeDiffDoc maps arbitrary bytes into repeated stress lines so fuzzing exercises
// Myers backtracking, hunk grouping, marker lines, and trailing-newline transitions.
func decodeDiffDoc(raw []byte, trailingNL bool) string {
	if len(raw) == 0 {
		return ""
	}
	const maxLines = 40
	n := min(len(raw), maxLines)
	lines := make([]string, n)
	for i := range n {
		lines[i] = diffAlphabet[int(raw[i])%len(diffAlphabet)]
	}
	doc := strings.Join(lines, "\n")
	if trailingNL {
		doc += "\n"
	}
	return doc
}

func assertUnifiedDiffRoundTrip(t *testing.T, oldText, newText string) {
	t.Helper()
	diff := configsync.UnifiedDiff(oldText, newText, "a/f", "b/f")
	if oldText == newText {
		if diff != "" {
			t.Fatalf("expected empty diff for identical input, got %q", diff)
		}
		return
	}
	if diff == "" {
		t.Fatalf("expected non-empty diff for different inputs %q vs %q", oldText, newText)
	}

	hunks, err := parseUnifiedDiff(diff, "a/f", "b/f")
	if err != nil {
		t.Fatalf("parse diff failed: %v\ndiff:\n%s", err, diff)
	}
	if len(hunks) == 0 {
		t.Fatalf("expected at least one hunk:\n%s", diff)
	}

	gotNew, err := applyHunks(oldText, hunks, false)
	if err != nil {
		t.Fatalf("forward apply failed: %v\ndiff:\n%s", err, diff)
	}
	if d := cmp.Diff(newText, gotNew); d != "" {
		t.Fatalf("forward apply mismatch (-want +got):\n%s\ndiff:\n%s", d, diff)
	}

	gotOld, err := applyHunks(newText, hunks, true)
	if err != nil {
		t.Fatalf("reverse apply failed: %v\ndiff:\n%s", err, diff)
	}
	if d := cmp.Diff(oldText, gotOld); d != "" {
		t.Fatalf("reverse apply mismatch (-want +got):\n%s\ndiff:\n%s", d, diff)
	}

	// Verify hunk headers stay strictly non-overlapping in both old and new coordinates.
	prevOldEnd, prevNewEnd := -1, -1
	for i, h := range hunks {
		oldPos := h.oldStart
		if h.oldCount > 0 {
			oldPos = h.oldStart - 1
		}
		newPos := h.newStart
		if h.newCount > 0 {
			newPos = h.newStart - 1
		}
		if oldPos < prevOldEnd || newPos < prevNewEnd {
			t.Fatalf("hunk %d overlaps previous hunk:\n%s", i, diff)
		}
		prevOldEnd = oldPos + h.oldCount
		prevNewEnd = newPos + h.newCount
	}
}

func FuzzUnifiedDiffRoundTrip(f *testing.F) {
	f.Add([]byte{}, []byte{}, false, false)
	f.Add([]byte{0, 1, 2}, []byte{0, 1, 2}, true, true)
	f.Add([]byte{0, 1, 2}, []byte{0, 1, 2}, false, true)
	f.Add([]byte{0, 4, 5, 6, 7, 8}, []byte{1, 4, 5, 8, 2}, true, false)
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 0}, []byte{0, 1, 0, 2, 0, 3, 0}, true, true)
	f.Add([]byte{8}, []byte{8, 8}, false, true)

	f.Fuzz(func(t *testing.T, oldRaw, newRaw []byte, oldNL, newNL bool) {
		oldText := decodeDiffDoc(oldRaw, oldNL)
		newText := decodeDiffDoc(newRaw, newNL)
		assertUnifiedDiffRoundTrip(t, oldText, newText)
	})
}
