package github

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	ghTimeout = 120 * time.Second
)

var (
	errNotFound  = errors.New("http 404")
	errForbidden = errors.New("http 403 plan gated")

	defaultBranchRules = []string{"deletion", "non_fast_forward", "required_linear_history"}
	planGated403       = []string{
		"upgrade to github ",
		"make this repository public to enable this feature",
		"not available on your current plan",
	}
)

type apiError struct {
	kind error
	msg  string
}

func (e *apiError) Error() string { return e.msg }
func (e *apiError) Unwrap() error { return e.kind }

type client struct {
	r        runner.Runner
	stderr   io.Writer
	mu       sync.Mutex
	ghBin    string
	ghBinSet bool
}

func newClient(r runner.Runner, stderr io.Writer) *client {
	return &client{r: r, stderr: stderr}
}

func (c *client) logLine(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _ = io.WriteString(c.stderr, line+"\n")
}

func (c *client) resolveGH() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ghBinSet {
		c.ghBin, _ = c.r.Which("gh")
		c.ghBinSet = true
	}
	if c.ghBin == "" {
		return "", errors.New("gh is not on PATH; install it and run `gh auth login`")
	}
	return c.ghBin, nil
}

func formatShellArg(a string) string {
	if a == "" {
		return "''"
	}
	safe := true
	for i := range len(a) {
		ch := a[i]
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') &&
			!strings.ContainsRune("@%_+=:,./-", rune(ch)) {
			safe = false
			break
		}
	}
	if safe {
		return a
	}
	return "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
}

func formatCommand(args []string) string {
	parts := make([]string, len(args)+1)
	parts[0] = "gh"
	for i, a := range args {
		parts[i+1] = formatShellArg(a)
	}
	return strings.Join(parts, " ")
}

func (c *client) execGH(ctx context.Context, input, shown string, args []string) (runner.CommandResult, error) {
	ghBin, err := c.resolveGH()
	if err != nil {
		return runner.CommandResult{}, err
	}
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, ghBin)
	argv = append(argv, args...)
	res, err := c.r.Run(ctx, argv, runner.RunOptions{
		Input:   input,
		Env:     map[string]string{"GH_PROMPT_DISABLED": "1"},
		Timeout: ghTimeout,
		Check:   false,
	})
	if err != nil {
		if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout || errors.Is(err, context.DeadlineExceeded) {
			return runner.CommandResult{}, fmt.Errorf("%s: timed out after %d s: %w", shown, int(ghTimeout.Seconds()), err)
		}
		return runner.CommandResult{}, fmt.Errorf("%s: failed to execute gh (%w)", shown, err)
	}
	return res, nil
}

func (c *client) gh(ctx context.Context, body any, args ...string) (string, error) {
	var input string
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		input = string(b)
	}
	shown := formatCommand(args)
	res, err := c.execGH(ctx, input, shown, args)
	if err != nil {
		return "", err
	}
	if res.ReturnCode != 0 {
		rawDetail := res.Stderr
		if strings.TrimSpace(rawDetail) == "" {
			rawDetail = res.Stdout
		}
		detail := runner.DiagnosticTail(rawDetail, 300)
		if detail == "" {
			detail = fmt.Sprintf("exit status %d", res.ReturnCode)
		}
		lowErr := strings.ToLower(res.Stderr)
		if strings.Contains(res.Stderr, "(HTTP 403)") && slices.ContainsFunc(planGated403, func(m string) bool {
			return strings.Contains(lowErr, m)
		}) {
			return "", &apiError{kind: errForbidden, msg: shown + ": " + detail}
		}
		if strings.Contains(res.Stderr, "(HTTP 404)") {
			return "", &apiError{kind: errNotFound, msg: shown + ": " + detail}
		}
		return "", errors.New(shown + ": " + detail)
	}
	return res.Stdout, nil
}

func (c *client) apiGet(ctx context.Context, path string, paginate bool, key string) (jsontext.Value, error) {
	args := []string{"api", "--method", "GET"}
	if paginate {
		args = append(args, "--paginate", "--slurp")
	}
	args = append(args, path)
	out, err := c.gh(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	raw := jsontext.Value(bytes.TrimSpace([]byte(out)))
	if !raw.IsValid() {
		return nil, fmt.Errorf("GET %s: gh returned invalid JSON", path)
	}
	if !paginate {
		return raw, nil
	}
	var pages []jsontext.Value
	if err := json.Unmarshal(raw, &pages); err != nil {
		return nil, fmt.Errorf("%s: expected a JSON array of pages", path)
	}
	var combined []jsontext.Value
	for _, page := range pages {
		if key != "" {
			rec, err := decodeRecord(page, path)
			if err != nil {
				return nil, err
			}
			rawList := rec[key]
			if len(rawList) == 0 || isJSONNull(rawList) {
				continue
			}
			items, err := decodeSlice(rawList, path)
			if err != nil {
				return nil, err
			}
			combined = append(combined, items...)
			continue
		}
		items, err := decodeSlice(page, path)
		if err != nil {
			return nil, err
		}
		combined = append(combined, items...)
	}
	b, err := json.Marshal(combined)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(b), nil
}

func (c *client) apiGetRecord(ctx context.Context, path string) (rawRecord, error) {
	raw, err := c.apiGet(ctx, path, false, "")
	if err != nil {
		return nil, err
	}
	return decodeRecord(raw, path)
}

func (c *client) apiGetRecords(ctx context.Context, path string, paginate bool, key, label string) ([]rawRecord, error) {
	raw, err := c.apiGet(ctx, path, paginate, key)
	if err != nil {
		return nil, err
	}
	return decodeRecords(raw, label)
}

func (c *client) enabled(ctx context.Context, path string, noContent bool) (bool, error) {
	if noContent {
		_, err := c.gh(ctx, nil, "api", "--method", "GET", path)
		if err != nil {
			if errors.Is(err, errNotFound) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
	rec, err := c.apiGetRecord(ctx, path)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		return false, err
	}
	b, ok := decodeBool(rec["enabled"])
	return ok && b, nil
}

func (c *client) write(ctx context.Context, method, path string, body record) error {
	c.logLine(method + " " + path)
	args := []string{"api", "--method", method}
	var payload any
	if body != nil {
		args = append(args, "--input", "-")
		payload = body
	}
	args = append(args, path)
	_, err := c.gh(ctx, payload, args...)
	return err
}

func redactSecretValue(text, value string) string {
	if value == "" {
		return text
	}
	text = strings.ReplaceAll(text, value, "[REDACTED]")
	if trimmed := strings.TrimSpace(value); trimmed != "" && trimmed != value {
		text = strings.ReplaceAll(text, trimmed, "[REDACTED]")
	}
	if strings.ContainsAny(value, "\r\n") {
		for line := range strings.SplitSeq(value, "\n") {
			line = strings.TrimSpace(line)
			if len(line) >= 8 {
				text = strings.ReplaceAll(text, line, "[REDACTED]")
			}
		}
	}
	return text
}

func (c *client) setEnvSecret(ctx context.Context, repository, envName, name, value string) error {
	args := []string{"secret", "set", name, "--repo", repository, "--env", envName}
	shown := formatCommand(args)
	c.logLine(shown)
	res, err := c.execGH(ctx, value, shown, args)
	if err != nil {
		return err
	}
	if res.ReturnCode != 0 {
		rawDetail := res.Stderr
		if strings.TrimSpace(rawDetail) == "" {
			rawDetail = res.Stdout
		}
		// Redact before truncating so secrets crossing the tail boundary cannot leak a suffix.
		detail := runner.DiagnosticTail(redactSecretValue(rawDetail, value), 300)
		if detail == "" {
			detail = fmt.Sprintf("exit status %d", res.ReturnCode)
		}
		return errors.New(shown + ": " + detail)
	}
	return nil
}
