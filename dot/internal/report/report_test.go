package report_test

import (
	"bytes"
	"encoding/json/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

var ansiSGR = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string {
	return ansiSGR.ReplaceAllString(s, "")
}

func TestWriteTablePlainStyledAndClipped(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	rows := [][]string{{"alpha", "10", ""}, {"b", "2", "ok"}}
	var plain bytes.Buffer
	if err := report.WriteTable(&plain, []string{"NAME", "COUNT", "NOTE"}, rows, report.TableOptions{RightCols: []int{1}}); err != nil {
		t.Fatal(err)
	}
	wantPlain := "NAME   COUNT  NOTE\nalpha     10\nb          2  ok\n"
	if plain.String() != wantPlain {
		t.Fatalf("plain =\n%q\nwant\n%q", plain.String(), wantPlain)
	}

	var dirtyPipe bytes.Buffer
	if err := report.WriteTable(&dirtyPipe, []string{"H\x1b[31mDR"}, [][]string{{"row1\nrow2\x1b[2J"}}, report.TableOptions{NoColor: true}); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(dirtyPipe.String(), '\x1b') || strings.Contains(dirtyPipe.String(), "row1\nrow2") {
		t.Fatalf("piped WriteTable did not sanitize control chars/newlines: %q", dirtyPipe.String())
	}

	var styled testkit.TTYBuffer
	err := report.WriteTable(&styled, []string{"NAME", "COUNT", "NOTE"}, rows, report.TableOptions{
		RightCols: []int{1},
		CellStyle: func(_, col int, val string) string {
			if col == 0 {
				return "bold"
			}
			if val == "ok" {
				return "pass"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(styled.String(), "\x1b[1;34mNAME\x1b[0m") || !strings.Contains(styled.String(), "\x1b[1;32mok\x1b[0m") {
		t.Fatalf("missing expected ANSI styling: %q", styled.String())
	}
	if stripANSI(styled.String()) != wantPlain {
		t.Fatalf("stripped styled != plain:\n%q\n%q", stripANSI(styled.String()), wantPlain)
	}
}

func TestUseColorStatusLineDisplayPathWriteJSON(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	if report.UseColor(&bytes.Buffer{}, false) {
		t.Fatal("pipe should not use color")
	}
	if !report.UseColor(&testkit.TTYBuffer{}, false) {
		t.Fatal("tty should use color")
	}
	if report.UseColor(&testkit.TTYBuffer{}, true) {
		t.Fatal("noColor should disable color on tty")
	}
	t.Setenv("TERM", "dumb")
	if report.UseColor(&testkit.TTYBuffer{}, false) {
		t.Fatal("TERM=dumb should disable color")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "1")
	if report.UseColor(&testkit.TTYBuffer{}, false) {
		t.Fatal("NO_COLOR should disable color")
	}

	t.Setenv("NO_COLOR", "")
	var pipeErr bytes.Buffer
	report.StatusLine(&pipeErr, "Working...", false)()
	if pipeErr.Len() != 0 {
		t.Fatalf("pipe status line wrote %q", pipeErr.String())
	}
	var ttyErr testkit.TTYBuffer
	done := report.StatusLine(&ttyErr, "Working...", false)
	done()
	if !strings.Contains(ttyErr.String(), "\r\x1b[2mWorking...\x1b[0m") || !strings.HasSuffix(ttyErr.String(), "\r\x1b[K") {
		t.Fatalf("unexpected tty status line: %q", ttyErr.String())
	}
	var dirtyErr testkit.TTYBuffer
	report.StatusLine(&dirtyErr, "bad\x1b[31mred\r\n", true)()
	if strings.Contains(dirtyErr.String(), "bad\x1b[31m") || strings.Contains(dirtyErr.String(), "red\r\n") {
		t.Fatalf("StatusLine leaked raw control sequence: %q", dirtyErr.String())
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := report.DisplayPathInHome(home+"/nested/cfg.json", home); got != "~/nested/cfg.json" {
		t.Fatalf("DisplayPathInHome = %q, want ~/nested/cfg.json", got)
	}
	if got := report.DisplayPathInHome(home, home); got != "~" {
		t.Fatalf("DisplayPathInHome(home, home) = %q, want ~", got)
	}
	if got := report.DisplayPathInHome("/var/other", ""); got != "/var/other" {
		t.Fatalf("DisplayPathInHome empty home = %q, want /var/other", got)
	}

	var jsonPipe bytes.Buffer
	var jsonTTY testkit.TTYBuffer
	payload := map[string]int{"z": 2, "a": 1}
	if err := report.WriteJSON(&jsonPipe, payload); err != nil {
		t.Fatal(err)
	}
	if err := report.WriteJSON(&jsonTTY, payload); err != nil {
		t.Fatal(err)
	}
	if jsonPipe.String() != "{\"a\":1,\"z\":2}\n" {
		t.Fatalf("pipe JSON must be compact and deterministic: %q", jsonPipe.String())
	}
	if !strings.Contains(strings.TrimSpace(jsonTTY.String()), "\n  ") {
		t.Fatalf("TTY JSON must be indented: %q", jsonTTY.String())
	}

	t.Setenv("TERM", "dumb")
	var jsonDumbTTY testkit.TTYBuffer
	if err := report.WriteJSON(&jsonDumbTTY, payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.TrimSpace(jsonDumbTTY.String()), "\n") {
		t.Fatalf("TERM=dumb TTY JSON must be compact: %q", jsonDumbTTY.String())
	}

	if got := report.FormatInt(1234567); got != "1,234,567" {
		t.Fatalf("FormatInt = %q, want 1,234,567", got)
	}

	t.Setenv("TERM", "xterm-256color")
	var errPipe bytes.Buffer
	if err := report.WriteJSONError(&errPipe, "usage_error", "bad flag", ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.TrimSpace(errPipe.String()), "\n") {
		t.Fatalf("pipe JSON error must be compact: %q", errPipe.String())
	}
	if strings.Contains(errPipe.String(), `"hint"`) {
		t.Fatalf("empty hint must be omitted: %q", errPipe.String())
	}
	var envNoHint report.ErrorEnvelope
	if err := json.Unmarshal(errPipe.Bytes(), &envNoHint); err != nil || envNoHint.ErrorCode != "usage_error" || envNoHint.Message != "bad flag" || envNoHint.Hint != "" {
		t.Fatalf("unexpected error envelope without hint: %v %+v (%q)", err, envNoHint, errPipe.String())
	}

	var errTTY testkit.TTYBuffer
	if err := report.WriteJSONError(&errTTY, "runtime_error", "boom", "Retry later."); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.TrimSpace(errTTY.String()), "\n  ") {
		t.Fatalf("TTY JSON error must be indented: %q", errTTY.String())
	}
	var envWithHint report.ErrorEnvelope
	if err := json.Unmarshal(errTTY.Bytes(), &envWithHint); err != nil || envWithHint.ErrorCode != "runtime_error" || envWithHint.Message != "boom" || envWithHint.Hint != "Retry later." {
		t.Fatalf("unexpected error envelope with hint: %v %+v (%q)", err, envWithHint, errTTY.String())
	}

	t.Setenv("TERM", "dumb")
	var errDumbTTY testkit.TTYBuffer
	if err := report.WriteJSONError(&errDumbTTY, "runtime_error", "boom", ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.TrimSpace(errDumbTTY.String()), "\n") {
		t.Fatalf("TERM=dumb TTY JSON error must be compact: %q", errDumbTTY.String())
	}
}

func TestWriteTableSanitizesUntrustedCellsOnTTY(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	rows := [][]string{
		{"bad\x1b[31mred\x1b[0m", "bidi\u202e\u009b31m\r\ntag\U000e0061"},
		{"ok\u2705\ufe0f", "clean"},
	}
	var tty testkit.TTYBuffer
	if err := report.WriteTable(&tty, []string{"NAME", "DETAIL"}, rows, report.TableOptions{NoColor: true}); err != nil {
		t.Fatal(err)
	}
	out := tty.String()
	for _, raw := range []string{"\x1b", "\u202e", "\u009b", "\U000e0061", "\r"} {
		if strings.Contains(out, raw) {
			t.Fatalf("TTY table output leaked raw control/unsafe rune %q:\n%q", raw, out)
		}
	}
	if strings.Count(out, "\n") != 3 {
		t.Fatalf("embedded newline broke table row count:\n%q", out)
	}
	if !strings.Contains(out, "ok\u2705\ufe0f") {
		t.Fatalf("benign emoji VS16 was stripped from TTY table:\n%q", out)
	}
}

func TestFormatIntAndWriteTableTabsRaggedRows(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   int
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1,000"},
		{-42, "-42"},
		{-1234567, "-1,234,567"},
	} {
		if got := report.FormatInt(tc.in); got != tc.want {
			t.Errorf("FormatInt(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
	var buf bytes.Buffer
	if err := report.WriteTable(&buf, []string{"A", "B"}, [][]string{{"x\ty", "1"}, {"short"}}, report.TableOptions{NoColor: true}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "\t") {
		t.Fatalf("WriteTable leaked literal tab: %q", buf.String())
	}
	want := "A      B\nx y    1\nshort\n"
	if buf.String() != want {
		t.Fatalf("WriteTable tabs/ragged =\n%q\nwant\n%q", buf.String(), want)
	}

	var partial bytes.Buffer
	err := report.WriteJSON(&partial, map[string]any{"ok": 1, "bad": make(chan int)})
	if err == nil {
		t.Fatal("expected WriteJSON marshal error for chan")
	}
	if partial.Len() != 0 {
		t.Fatalf("WriteJSON wrote partial output on error: %q", partial.String())
	}
}
