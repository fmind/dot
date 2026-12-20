package report_test

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/report"
)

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
	if report.StripANSI(styled.String()) != wantPlain {
		t.Fatalf("stripped styled != plain:\n%q\n%q", report.StripANSI(styled.String()), wantPlain)
	}

	t.Setenv("COLUMNS", "40")
	long := "very long diagnostic detail message that exceeds forty columns"
	var pipeOut bytes.Buffer
	var ttyOut ttyBuffer
	_ = report.WriteTable(&pipeOut, []string{"CHECK", "DETAILS"}, [][]string{{"disk", long}}, report.TableOptions{Clip: true})
	_ = report.WriteTable(&ttyOut, []string{"CHECK", "DETAILS"}, [][]string{{"disk", long}}, report.TableOptions{
		Clip:      true,
		CellStyle: func(_, col int, _ string) string { return map[int]string{0: "bold", 1: "dim"}[col] },
	})
	if !strings.Contains(pipeOut.String(), long) {
		t.Fatal("pipe output must not clip")
	}
	clipped := strings.Split(strings.TrimSuffix(ttyOut.String(), "\n"), "\n")[1]
	if !strings.HasSuffix(clipped, "…\x1b[0m") {
		t.Fatalf("clipped row = %q, want suffix …\\x1b[0m", clipped)
	}
	if got := utf8.RuneCountInString(report.StripANSI(clipped)); got != 40 {
		t.Fatalf("clipped visible width = %d, want 40", got)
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

	if got := report.FormatInt(1234567); got != "1,234,567" {
		t.Fatalf("FormatInt = %q, want 1,234,567", got)
	}
}
