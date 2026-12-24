// Package gwstool provides isolated gws subprocess helpers and Workspace CLI tools.
package gwstool

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

var (
	bearerRE  = regexp.MustCompile(`(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]+`)
	tokenKVRE = regexp.MustCompile(`(?i)\b(access_token|refresh_token|id_token|token|client_secret)((?:\\*["'])?\s*[:=]\s*(?:\\*["'])?)(?:\\+[^"'\\\s]|[^\s"',;&}\\])+`)
)

// RedactText masks bearer and OAuth token fields before printing error diagnostics.
func RedactText(text string) string {
	masked := bearerRE.ReplaceAllString(text, "${1} [REDACTED]")
	return tokenKVRE.ReplaceAllString(masked, "${1}${2}[REDACTED]")
}

// Session owns a temporary directory containing an empty 0600 .env sentinel so gws never reads project .env files.
type Session struct {
	Dir string
}

// NewSession creates an isolated gws working directory containing a 0600 .env sentinel.
func NewSession(prefix string) (*Session, error) {
	dir, err := os.MkdirTemp("", prefix+"*")
	if err != nil {
		return nil, err
	}
	//nolint:gosec // G304: sentinel file created exclusively inside a freshly created temp dir.
	f, err := os.OpenFile(filepath.Join(dir, ".env"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	_ = f.Close()
	return &Session{Dir: dir}, nil
}

// Close removes the isolated session directory and its staged contents.
func (s *Session) Close() {
	if s != nil && s.Dir != "" {
		_ = os.RemoveAll(s.Dir)
	}
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit])
}

func marshalRedacted(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return truncateRunes(RedactText(fmt.Sprintf("%v", v)), 300)
	}
	return truncateRunes(RedactText(string(b)), 300)
}

// ParseGWSJSON extracts the trailing JSON object from gws stdout and rejects API error objects.
func ParseGWSJSON(raw, label string) (map[string]any, error) {
	text := strings.TrimSpace(raw)
	for pos := range len(text) {
		if (pos == 0 || text[pos-1] == '\n') && text[pos] == '{' {
			dec := jsontext.NewDecoder(strings.NewReader(text[pos:]))
			var obj map[string]any
			if err := json.UnmarshalDecode(dec, &obj); err != nil {
				// Fail closed on the first line-leading `{` so truncated envelopes never parse an inner object.
				break
			}
			if strings.TrimSpace(text[pos+int(dec.InputOffset()):]) == "" && obj != nil {
				if apiErr, hasErr := obj["error"]; hasErr {
					return nil, fmt.Errorf("%s: Google API error: %s", label, marshalRedacted(apiErr))
				}
				return obj, nil
			}
			break
		}
	}
	return nil, fmt.Errorf("%s: expected valid JSON object on stdout, got: %s", label, truncateRunes(RedactText(text), 200))
}

func extractJSONError(raw string) string {
	stripped := strings.TrimSpace(raw)
	if stripped == "" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(stripped), &obj); err != nil {
		return ""
	}
	apiErr, hasErr := obj["error"]
	if !hasErr {
		return ""
	}
	return marshalRedacted(apiErr)
}

func summarizeGWSError(stderr, stdout string, rc int) (combined, summary string) {
	var parts []string
	if s := strings.TrimSpace(stderr); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(stdout); s != "" {
		parts = append(parts, s)
	}
	combined = strings.Join(parts, "\n")
	if combined == "" {
		return "", fmt.Sprintf("exit code %d", rc)
	}
	for _, cand := range []string{stdout, stderr} {
		if msg := extractJSONError(cand); msg != "" {
			return combined, msg
		}
	}
	var parsed any
	if err := json.Unmarshal([]byte(combined), &parsed); err == nil {
		payload := parsed
		if m, ok := parsed.(map[string]any); ok {
			if inner, has := m["error"]; has {
				payload = inner
			}
		}
		return combined, marshalRedacted(payload)
	}
	var collapsed []string
	for line := range strings.SplitSeq(combined, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			collapsed = append(collapsed, s)
		}
	}
	return combined, truncateRunes(RedactText(strings.Join(collapsed, " ")), 300)
}

// RunOptions configures one isolated gws invocation.
type RunOptions struct {
	Dir            string
	Context        string
	Timeout        time.Duration
	RetryTransient bool
}

// RunGWS executes `gws` with `--format json` in opts.Dir and parses its JSON response.
func RunGWS(ctx context.Context, r runner.Runner, args []string, opts RunOptions) (map[string]any, error) {
	gwsBin, ok := r.Which("gws")
	if !ok {
		return nil, errors.New("`gws` not found on PATH; install github:googleworkspace/cli and run `dot login workspace`")
	}
	label := opts.Context
	if label == "" {
		n := min(len(args), 3)
		label = "gws " + strings.Join(args[:n], " ")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	hasFormat := slices.ContainsFunc(args, func(a string) bool {
		return a == "--format" || strings.HasPrefix(a, "--format=")
	})
	cmd := make([]string, 0, len(args)+3)
	cmd = append(cmd, gwsBin)
	cmd = append(cmd, args...)
	if !hasFormat {
		cmd = append(cmd, "--format", "json")
	}
	attempts := 1
	if opts.RetryTransient {
		attempts = 2
	}
	var lastMsg string
	for attempt := range attempts {
		res, err := r.Run(ctx, cmd, runner.RunOptions{Dir: opts.Dir, Timeout: timeout, Check: false})
		if err != nil {
			_, isTimeout := errors.AsType[*errs.TimeoutError](err)
			if isTimeout || errors.Is(err, context.DeadlineExceeded) {
				return nil, fmt.Errorf("%s timed out after %d s; check its state before rerunning: %w", label, int(timeout.Seconds()), err)
			}
			return nil, fmt.Errorf("%s failed: %w", label, err)
		}
		if res.ReturnCode == 0 {
			return ParseGWSJSON(res.Stdout, label)
		}
		rawErr, msg := summarizeGWSError(res.Stderr, res.Stdout, res.ReturnCode)
		lastMsg = msg
		if attempt == 0 && opts.RetryTransient && strings.Contains(rawErr, "HTTP request failed") {
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		}
		break
	}
	return nil, fmt.Errorf("%s failed: %s", label, lastMsg)
}
