package github

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

const ghTimeout = 120 * time.Second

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
	sem      chan struct{}
	mu       sync.Mutex
	ghBin    string
	ghBinSet bool
}

func newClient(r runner.Runner) *client {
	return &client{
		r:   r,
		sem: make(chan struct{}, maxWorkersLimit),
	}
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

func formatCommand(args []string) string {
	parts := make([]string, len(args)+1)
	parts[0] = "gh"
	for i, a := range args {
		parts[i+1] = runner.ShellQuote(a)
	}
	return strings.Join(parts, " ")
}

func (c *client) execGH(ctx context.Context, input, shown string, args []string) (runner.CommandResult, error) {
	ghBin, err := c.resolveGH()
	if err != nil {
		return runner.CommandResult{}, err
	}
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return runner.CommandResult{}, ctx.Err()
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
			var obj map[string]jsontext.Value
			if err := json.Unmarshal(page, &obj); err != nil || page.Kind() != '{' {
				return nil, fmt.Errorf("%s: expected a JSON object", path)
			}
			rawList := obj[key]
			if len(rawList) == 0 || isJSONNull(rawList) {
				continue
			}
			var items []jsontext.Value
			if err := json.Unmarshal(rawList, &items); err != nil || rawList.Kind() != '[' {
				return nil, fmt.Errorf("%s: expected a JSON array", path)
			}
			combined = append(combined, items...)
			continue
		}
		var items []jsontext.Value
		if err := json.Unmarshal(page, &items); err != nil || page.Kind() != '[' {
			return nil, fmt.Errorf("%s: expected a JSON array", path)
		}
		combined = append(combined, items...)
	}
	b, err := json.Marshal(combined)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(b), nil
}

func apiGetTyped[T any](ctx context.Context, c *client, path string, paginate bool, key, label string) (T, error) {
	var zero T
	raw, err := c.apiGet(ctx, path, paginate, key)
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return zero, fmt.Errorf("%s: unexpected JSON shape: %w", label, err)
	}
	return out, nil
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
	resp, err := apiGetTyped[ghEnabledResponse](ctx, c, path, false, "", path)
	if err != nil {
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		return false, err
	}
	return resp.Enabled != nil && *resp.Enabled, nil
}

func (c *client) write(ctx context.Context, method, path string, body any) error {
	args := []string{"api", "--method", method}
	if body != nil {
		args = append(args, "--input", "-")
	}
	args = append(args, path)
	_, err := c.gh(ctx, body, args...)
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
