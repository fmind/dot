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
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("CLICOLOR", "")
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
	if err := report.WriteTable(&dirtyPipe, []string{"H\x1b[31mDR"}, [][]string{{"row1\nrow2\x1b[2J"}}, report.TableOptions{ColorMode: report.ColorNever}); err != nil {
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
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")

	if report.UseColorMode(&bytes.Buffer{}, report.ColorAuto) {
		t.Fatal("pipe should not use color")
	}
	if !report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("tty should use color")
	}
	t.Setenv("CLICOLOR", "0")
	if report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("CLICOLOR=0 should disable color on tty")
	}
	t.Setenv("FORCE_COLOR", "1")
	if !report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("FORCE_COLOR=1 should override CLICOLOR=0")
	}
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "1")
	if !report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("CLICOLOR_FORCE=1 should override CLICOLOR=0")
	}
	t.Setenv("CLICOLOR_FORCE", "")
	if report.UseColorMode(&testkit.TTYBuffer{}, report.ColorNever) {
		t.Fatal("ColorNever should disable color")
	}
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "dumb")
	if report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("TERM=dumb should disable color")
	}
	t.Setenv("FORCE_COLOR", "1")
	if !report.UseColorMode(&bytes.Buffer{}, report.ColorAuto) {
		t.Fatal("FORCE_COLOR should enable color")
	}
	if report.UseColorMode(&bytes.Buffer{}, report.ColorNever) {
		t.Fatal("ColorNever should override FORCE_COLOR")
	}
	t.Setenv("NO_COLOR", "1")
	if report.UseColorMode(&testkit.TTYBuffer{}, report.ColorAuto) {
		t.Fatal("NO_COLOR should disable color")
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	var pipeErr bytes.Buffer
	report.StatusLineMode(&pipeErr, "Working...", report.ColorAuto)()
	if pipeErr.Len() != 0 {
		t.Fatalf("pipe status line wrote %q", pipeErr.String())
	}
	var ttyErr testkit.TTYBuffer
	done := report.StatusLineMode(&ttyErr, "Working...", report.ColorAuto)
	done()
	if !strings.Contains(ttyErr.String(), "\r\x1b[2mWorking...\x1b[0m") || !strings.HasSuffix(ttyErr.String(), "\r\x1b[K") {
		t.Fatalf("unexpected tty status line: %q", ttyErr.String())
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
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("CLICOLOR", "")
	t.Setenv("TERM", "xterm-256color")

	rows := [][]string{
		{"bad\x1b[31mred\x1b[0m", "bidi\u202e\u009b31m\r\ntag\U000e0061fill\u3164"},
		{"ok\u2705\ufe0f", "clean"},
	}
	var tty testkit.TTYBuffer
	if err := report.WriteTable(&tty, []string{"NAME", "DETAIL"}, rows, report.TableOptions{ColorMode: report.ColorNever}); err != nil {
		t.Fatal(err)
	}
	out := tty.String()
	for _, raw := range []string{"\x1b", "\u202e", "\u009b", "\U000e0061", "\u3164", "\r"} {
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

func TestColorModeParsingAndResolution(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("CLICOLOR", "0")
	t.Setenv("TERM", "dumb")

	for _, tc := range []struct {
		raw  string
		want report.ColorMode
	}{
		{"", report.ColorAuto},
		{"auto", report.ColorAuto},
		{"always", report.ColorAlways},
		{"never", report.ColorNever},
	} {
		got, err := report.ParseColorMode(tc.raw)
		if err != nil || got != tc.want {
			t.Fatalf("ParseColorMode(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
	if _, err := report.ParseColorMode("rainbow"); err == nil {
		t.Fatal("expected error for invalid color mode")
	}

	// ColorAlways overrides NO_COLOR, CLICOLOR=0, TERM=dumb, and non-TTY streams.
	if !report.UseColorMode(&bytes.Buffer{}, report.ColorAlways) {
		t.Fatal("ColorAlways must enable color on pipe even with NO_COLOR=1")
	}
	// ColorNever overrides FORCE_COLOR and TTY.
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("FORCE_COLOR", "1")
	if report.UseColorMode(&testkit.TTYBuffer{}, report.ColorNever) {
		t.Fatal("ColorNever must disable color even with FORCE_COLOR=1 on TTY")
	}

	// WriteTable honors ColorMode: ColorAlways emits ANSI on pipe and still sanitizes untrusted cells.
	var pipe bytes.Buffer
	if err := report.WriteTable(&pipe, []string{"K", "V"}, [][]string{{"a", "bad\x1b[31m\r\n"}}, report.TableOptions{
		ColorMode: report.ColorAlways,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pipe.String(), "\x1b[1;34mK\x1b[0m") {
		t.Fatalf("expected ANSI header with ColorAlways on pipe, got %q", pipe.String())
	}
	if strings.Contains(pipe.String(), "bad\x1b[31m") || strings.Count(pipe.String(), "\n") != 2 {
		t.Fatalf("ColorAlways pipe table leaked raw control/newline: %q", pipe.String())
	}

	// StatusLineMode honors ColorAlways on interactive TTY even with NO_COLOR=1.
	t.Setenv("NO_COLOR", "1")
	var ttyErr testkit.TTYBuffer
	report.StatusLineMode(&ttyErr, "Working...", report.ColorAlways)()
	if !strings.Contains(ttyErr.String(), "\x1b[2mWorking...\x1b[0m") {
		t.Fatalf("expected ANSI status line with ColorAlways, got %q", ttyErr.String())
	}
	// StatusLineMode sanitizes untrusted ANSI/control characters.
	var dirtyErr testkit.TTYBuffer
	report.StatusLineMode(&dirtyErr, "bad\x1b[31mred\r\n", report.ColorNever)()
	if strings.Contains(dirtyErr.String(), "bad\x1b[31m") || strings.Contains(dirtyErr.String(), "red\r\n") {
		t.Fatalf("StatusLineMode leaked raw control sequence: %q", dirtyErr.String())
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
	if err := report.WriteTable(&buf, []string{"A", "B"}, [][]string{{"x\ty", "1"}, {"short"}}, report.TableOptions{ColorMode: report.ColorNever}); err != nil {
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
