package report_test

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/report"
)

var ansiSGR = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string {
	return ansiSGR.ReplaceAllString(s, "")
}

type ttyBuffer struct {
	bytes.Buffer
}

func (t *ttyBuffer) IsTTY() bool { return true }

func TestWriteTablePlainStyledAndClipped(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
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

	var styled ttyBuffer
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
	t.Setenv("TERM", "xterm-256color")

	if report.UseColor(&bytes.Buffer{}, false) {
		t.Fatal("pipe should not use color")
	}
	if !report.UseColor(&ttyBuffer{}, false) {
		t.Fatal("tty should use color")
	}
	t.Setenv("TERM", "dumb")
	if report.UseColor(&ttyBuffer{}, false) {
		t.Fatal("TERM=dumb should disable color")
	}
	t.Setenv("FORCE_COLOR", "1")
	if !report.UseColor(&bytes.Buffer{}, false) {
		t.Fatal("FORCE_COLOR should enable color")
	}
	if report.UseColor(&bytes.Buffer{}, true) {
		t.Fatal("--no-color should override FORCE_COLOR")
	}
	t.Setenv("NO_COLOR", "1")
	if report.UseColor(&ttyBuffer{}, false) {
		t.Fatal("NO_COLOR should disable color")
	}

	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	var pipeErr bytes.Buffer
	report.StatusLine(&pipeErr, "Working...", false)()
	if pipeErr.Len() != 0 {
		t.Fatalf("pipe status line wrote %q", pipeErr.String())
	}
	var ttyErr ttyBuffer
	done := report.StatusLine(&ttyErr, "Working...", false)
	done()
	if !strings.Contains(ttyErr.String(), "\r\x1b[2mWorking...\x1b[0m") || !strings.HasSuffix(ttyErr.String(), "\r\x1b[K") {
		t.Fatalf("unexpected tty status line: %q", ttyErr.String())
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := report.DisplayPath(home + "/sub/file"); got != "~/sub/file" {
		t.Fatalf("DisplayPath = %q, want ~/sub/file", got)
	}
	if got := report.DisplayPath("/var/other"); got != "/var/other" {
		t.Fatalf("DisplayPath = %q, want /var/other", got)
	}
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
	var jsonTTY ttyBuffer
	payload := map[string]int{"a": 1, "b": 2}
	if err := report.WriteJSON(&jsonPipe, payload); err != nil {
		t.Fatal(err)
	}
	if err := report.WriteJSON(&jsonTTY, payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.TrimSpace(jsonPipe.String()), "\n") {
		t.Fatalf("pipe JSON must be compact: %q", jsonPipe.String())
	}
	if !strings.Contains(strings.TrimSpace(jsonTTY.String()), "\n  ") {
		t.Fatalf("TTY JSON must be indented: %q", jsonTTY.String())
	}

	t.Setenv("TERM", "dumb")
	var jsonDumbTTY ttyBuffer
	if err := report.WriteJSON(&jsonDumbTTY, payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.TrimSpace(jsonDumbTTY.String()), "\n") {
		t.Fatalf("TERM=dumb TTY JSON must be compact: %q", jsonDumbTTY.String())
	}

	if got := report.FormatInt(1234567); got != "1,234,567" {
		t.Fatalf("FormatInt = %q, want 1,234,567", got)
	}
}

func TestWriteTableSanitizesUntrustedCellsOnTTY(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	t.Setenv("TERM", "xterm-256color")

	rows := [][]string{
		{"bad\x1b[31mred\x1b[0m", "bidi\u202e\u009b31m\r\ntag\U000e0061fill\u3164"},
		{"ok\u2705\ufe0f", "clean"},
	}
	var tty ttyBuffer
	if err := report.WriteTable(&tty, []string{"NAME", "DETAIL"}, rows, report.TableOptions{NoColor: true}); err != nil {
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
