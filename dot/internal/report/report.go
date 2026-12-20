package report

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

var ansiSGR = regexp.MustCompile(`\x1b\[[0-9;]*m`)

var styles = map[string]string{
	"bold":   "1",
	"dim":    "2",
	"header": "1;34",
	"pass":   "1;32",
	"warn":   "1;33",
	"fail":   "1;31",
	"skip":   "2",
	"accent": "36",
}

// TTYWriter can be implemented by in-process test buffers to simulate a terminal.
type TTYWriter interface {
	IsTTY() bool
}

// TableOptions configures WriteTable rendering.
type TableOptions struct {
	RightCols []int
	CellStyle func(row, col int, cell string) string
	NoColor   bool
	Clip      bool
}

// IsTTY reports whether w refers to an interactive terminal device.
func IsTTY(w io.Writer) bool {
	if tw, ok := w.(TTYWriter); ok {
		return tw.IsTTY()
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd())) // #nosec G115 -- file descriptor fits in int
}

// IsReaderTTY reports whether r refers to an interactive terminal device.
func IsReaderTTY(r io.Reader) bool {
	if tr, ok := r.(interface{ IsTTY() bool }); ok {
		return tr.IsTTY()
	}
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd())) // #nosec G115 -- file descriptor fits in int
}

// UseColor enables ANSI styling for interactive terminals, honoring --no-color, NO_COLOR, FORCE_COLOR, and TERM=dumb.
func UseColor(w io.Writer, noColor bool) bool {
	if noColor || os.Getenv("NO_COLOR") != "" {
		return false
	}
	if v := os.Getenv("FORCE_COLOR"); v != "" && v != "0" {
		return true
	}
	if v := os.Getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return IsTTY(w)
}

// Style wraps text in an ANSI SGR sequence when enabled and tone is known.
func Style(text, tone string, enabled bool) string {
	if !enabled || text == "" {
		return text
	}
	code, ok := styles[tone]
	if !ok {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// StripANSI removes ANSI SGR escape sequences from s.
func StripANSI(s string) string {
	return ansiSGR.ReplaceAllString(s, "")
}

func clipANSI(line string, width int) string {
	if width < 4 || utf8.RuneCountInString(StripANSI(line)) <= width {
		return line
	}
	var out strings.Builder
	vis, pos := 0, 0
	limit := width - 1
	hadANSI := false
	writeSegment := func(seg string) bool {
		for _, r := range seg {
			if vis >= limit {
				return false
			}
			out.WriteRune(r)
			vis++
		}
		return true
	}
	for _, loc := range ansiSGR.FindAllStringIndex(line, -1) {
		if !writeSegment(line[pos:loc[0]]) {
			break
		}
		out.WriteString(line[loc[0]:loc[1]])
		hadANSI = true
		pos = loc[1]
	}
	if vis < limit {
		writeSegment(line[pos:])
	}
	out.WriteRune('…')
	if hadANSI {
		out.WriteString("\x1b[0m")
	}
	return out.String()
}

func termColumns(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 0 { // #nosec G115 -- file descriptor fits in int
			return width
		}
	}
	if raw := os.Getenv("COLUMNS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return 120
}

// StatusLine displays a transient dim status line on an interactive stderr and returns its cleanup function.
func StatusLine(w io.Writer, msg string, noColor bool) func() {
	if !IsTTY(w) || os.Getenv("TERM") == "dumb" {
		return func() {}
	}
	text := Style(msg, "dim", UseColor(w, noColor))
	_, _ = io.WriteString(w, "\r"+text)
	return func() {
		_, _ = io.WriteString(w, "\r\x1b[K")
	}
}

func formatCell(cell string, width int, right, last bool, tone string, color bool) string {
	styled := Style(cell, tone, color)
	if last && !right {
		return styled
	}
	pad := strings.Repeat(" ", max(0, width-utf8.RuneCountInString(cell)))
	if right {
		return pad + styled
	}
	return styled + pad
}

// WriteTable renders a compact aligned table with two-space column gaps and optional TTY styling.
func WriteTable(w io.Writer, headers []string, rows [][]string, opts TableOptions) error {
	if len(headers) == 0 {
		return nil
	}
	tty := IsTTY(w)
	color := UseColor(w, opts.NoColor)
	maxWidth := 0
	if opts.Clip && tty {
		maxWidth = termColumns(w)
	}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, row := range rows {
		for i := range headers {
			if i < len(row) {
				if n := utf8.RuneCountInString(row[i]); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	last := len(headers) - 1
	emit := func(line string) error {
		line = strings.TrimRight(line, " \t")
		if maxWidth >= 40 {
			line = clipANSI(line, maxWidth)
		}
		_, err := io.WriteString(w, line+"\n")
		return err
	}

	headParts := make([]string, len(headers))
	for i, h := range headers {
		headParts[i] = formatCell(h, widths[i], slices.Contains(opts.RightCols, i), i == last, "header", color)
	}
	if err := emit(strings.Join(headParts, "  ")); err != nil {
		return err
	}
	for rIdx, row := range rows {
		parts := make([]string, len(headers))
		for cIdx := range headers {
			cell := ""
			if cIdx < len(row) {
				cell = row[cIdx]
			}
			tone := ""
			if opts.CellStyle != nil {
				tone = opts.CellStyle(rIdx, cIdx, cell)
			}
			parts[cIdx] = formatCell(cell, widths[cIdx], slices.Contains(opts.RightCols, cIdx), cIdx == last, tone, color)
		}
		if err := emit(strings.Join(parts, "  ")); err != nil {
			return err
		}
	}
	return nil
}

// DisplayPath abbreviates a path under the home directory with ~ for human output.
func DisplayPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	for _, candidate := range []string{home, resolveNoErr(home)} {
		if candidate == "" {
			continue
		}
		if rel, ok := relWithin(candidate, p); ok {
			if rel == "." {
				return "~"
			}
			return filepath.Join("~", rel)
		}
	}
	return p
}

func resolveNoErr(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func relWithin(base, target string) (string, bool) {
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

// WriteJSON emits one UTF-8 JSON document (indented on TTY, compact on pipes) followed by a newline.
func WriteJSON(w io.Writer, v any) error {
	var err error
	if IsTTY(w) {
		err = json.MarshalWrite(w, v, jsontext.WithIndent("  "), jsontext.EscapeForHTML(false))
	} else {
		err = json.MarshalWrite(w, v, jsontext.EscapeForHTML(false))
	}
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	_, err = io.WriteString(w, "\n")
	return err
}

// FormatInt formats an integer with comma thousands separators for human output.
func FormatInt(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out strings.Builder
	if neg {
		out.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}
