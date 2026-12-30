// Package report formats aligned tables, ANSI styling, deterministic JSON output, and sanitized text.
package report

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/fsx"
)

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

type ttyDetector interface {
	IsTTY() bool
}

// ColorMode selects ANSI styling behavior: auto, always, or never.
type ColorMode string

// Supported ColorMode values.
const (
	ColorAuto   ColorMode = "auto"
	ColorAlways ColorMode = "always"
	ColorNever  ColorMode = "never"
)

// ParseColorMode validates a color mode string (empty defaults to ColorAuto).
func ParseColorMode(raw string) (ColorMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ColorAuto):
		return ColorAuto, nil
	case string(ColorAlways):
		return ColorAlways, nil
	case string(ColorNever):
		return ColorNever, nil
	default:
		return "", fmt.Errorf("invalid --color value: %q (expected auto, always, or never)", raw)
	}
}

// TableOptions configures WriteTable rendering.
type TableOptions struct {
	RightCols []int
	CellStyle func(row, col int, cell string) string
	ColorMode ColorMode
}

// IsTTY reports whether w refers to an interactive terminal device.
func IsTTY(w io.Writer) bool {
	if tw, ok := w.(ttyDetector); ok {
		return tw.IsTTY()
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// IsReaderTTY reports whether r refers to an interactive terminal device.
func IsReaderTTY(r io.Reader) bool {
	if tr, ok := r.(ttyDetector); ok {
		return tr.IsTTY()
	}
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// UseColorMode resolves whether ANSI styling should be emitted for w under mode.
// ColorAlways overrides NO_COLOR and non-TTY streams. ColorNever overrides FORCE_COLOR and TTYs.
func UseColorMode(w io.Writer, mode ColorMode) bool {
	return UseColorModeWith(w, mode, os.Getenv)
}

// UseColorModeWith resolves ANSI styling for w under mode using getenv (defaulting to os.Getenv).
func UseColorModeWith(w io.Writer, mode ColorMode, getenv func(string) string) bool {
	if mode == ColorNever {
		return false
	}
	if mode == ColorAlways {
		return true
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv("NO_COLOR") != "" {
		return false
	}
	if v := getenv("FORCE_COLOR"); v != "" && v != "0" {
		return true
	}
	if v := getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if getenv("CLICOLOR") == "0" || getenv("TERM") == "dumb" {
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

func isInteractiveTTY(w io.Writer) bool {
	return IsTTY(w) && os.Getenv("TERM") != "dumb"
}

// StatusLineMode displays a transient dim status line on an interactive stderr under mode.
func StatusLineMode(w io.Writer, msg string, mode ColorMode) func() {
	if !isInteractiveTTY(w) {
		return func() {}
	}
	text := Style(SanitizeText(msg), "dim", UseColorMode(w, mode))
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

func computeColWidths(headers []string, rows [][]string) []int {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, row := range rows {
		for i := range headers {
			if i < len(row) {
				widths[i] = max(widths[i], utf8.RuneCountInString(row[i]))
			}
		}
	}
	return widths
}

// WriteTable renders a compact aligned table with two-space column gaps and optional TTY styling.
func WriteTable(w io.Writer, headers []string, rows [][]string, opts TableOptions) error {
	if len(headers) == 0 {
		return nil
	}
	mode := opts.ColorMode
	if mode == "" {
		mode = ColorAuto
	}
	color := UseColorMode(w, mode)
	safeHeaders := make([]string, len(headers))
	for i, h := range headers {
		safeHeaders[i] = strings.ReplaceAll(SanitizeText(h), "\t", " ")
	}
	safeRows := make([][]string, len(rows))
	for rIdx, row := range rows {
		clean := make([]string, len(row))
		for cIdx, cell := range row {
			clean[cIdx] = strings.ReplaceAll(SanitizeText(cell), "\t", " ")
		}
		safeRows[rIdx] = clean
	}
	rightCol := make(map[int]bool, len(opts.RightCols))
	for _, idx := range opts.RightCols {
		rightCol[idx] = true
	}
	widths := computeColWidths(safeHeaders, safeRows)
	last := len(safeHeaders) - 1
	emit := func(line string) error {
		_, err := io.WriteString(w, strings.TrimRight(line, " \t")+"\n")
		return err
	}

	headParts := make([]string, len(safeHeaders))
	for i, h := range safeHeaders {
		headParts[i] = formatCell(h, widths[i], rightCol[i], i == last, "header", color)
	}
	if err := emit(strings.Join(headParts, "  ")); err != nil {
		return err
	}
	for rIdx, row := range safeRows {
		parts := make([]string, len(safeHeaders))
		for cIdx := range safeHeaders {
			cell := ""
			if cIdx < len(row) {
				cell = row[cIdx]
			}
			tone := ""
			if opts.CellStyle != nil {
				tone = opts.CellStyle(rIdx, cIdx, cell)
			}
			parts[cIdx] = formatCell(cell, widths[cIdx], rightCol[cIdx], cIdx == last, tone, color)
		}
		if err := emit(strings.Join(parts, "  ")); err != nil {
			return err
		}
	}
	return nil
}

// DisplayPathInHome abbreviates a path under home with ~ for human output.
func DisplayPathInHome(p, home string) string {
	if home == "" {
		return p
	}
	if rel, ok := fsx.RelWithin(home, p); ok {
		if rel == "." {
			return "~"
		}
		return filepath.Join("~", rel)
	}
	if resolved := resolveNoErr(home); resolved != "" && resolved != home {
		if rel, ok := fsx.RelWithin(resolved, p); ok {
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

// WriteJSON emits one deterministic UTF-8 JSON document (indented on interactive TTYs, compact on pipes and dumb terminals) followed by a newline.
func WriteJSON(w io.Writer, v any) error {
	var buf bytes.Buffer
	var err error
	if isInteractiveTTY(w) {
		err = json.MarshalWrite(&buf, v, json.Deterministic(true), jsontext.WithIndent("  "))
	} else {
		err = json.MarshalWrite(&buf, v, json.Deterministic(true))
	}
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	buf.WriteByte('\n')
	_, err = w.Write(buf.Bytes())
	return err
}

// ErrorEnvelope is the structured JSON error payload emitted on stderr when --json is active.
type ErrorEnvelope struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
}

// WriteJSONError writes a structured JSON error envelope to w (pretty on interactive TTYs, compact on pipes and dumb terminals).
func WriteJSONError(w io.Writer, code, message, hint string) error {
	return WriteJSON(w, ErrorEnvelope{
		ErrorCode: code,
		Message:   message,
		Hint:      hint,
	})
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
