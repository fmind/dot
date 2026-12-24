// Package diagrams implements SVG auditing, variant contact sheets, and sandboxed VHS recording.
package diagrams

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/fmind/dot/dot/internal/runner"
)

var chromeNames = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"}

const macChromePath = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

func isExecFile(path string) bool {
	if path == "" {
		return false
	}
	//nolint:gosec // G703: checks user-configured CHROME or PATH-resolved browser executable.
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}

func resolveChrome(r runner.Runner) (string, error) {
	if rawEnv := os.Getenv("CHROME"); rawEnv != "" {
		if isExecFile(rawEnv) {
			return rawEnv, nil
		}
		if p, ok := r.Which(rawEnv); ok && isExecFile(p) {
			return p, nil
		}
		return "", fmt.Errorf("CHROME=%q is not an executable file; fix or unset CHROME", rawEnv)
	}
	for _, name := range chromeNames {
		if p, ok := r.Which(name); ok && isExecFile(p) {
			return p, nil
		}
	}
	if isExecFile(macChromePath) {
		return macChromePath, nil
	}
	return "", errors.New("no Chrome or Chromium found; set CHROME or use web-frontend/playwright to screenshot")
}

func fileURI(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if realPath, err := filepath.EvalSymlinks(abs); err == nil {
		abs = realPath
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String(), nil
}

func chromeScreenshot(ctx context.Context, r runner.Runner, source, out string, width, height float64, binary, profile string) (string, error) {
	var err error
	if binary == "" {
		binary, err = resolveChrome(r)
		if err != nil {
			return "", err
		}
	}
	if profile == "" {
		tmpDir, merr := os.MkdirTemp(filepath.Dir(out), ".svg-preview-*")
		if merr != nil {
			return "", merr
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		staged := filepath.Join(tmpDir, filepath.Base(out))
		if _, err := chromeScreenshot(ctx, r, source, staged, width, height, binary, filepath.Join(tmpDir, "profile")); err != nil {
			return "", err
		}
		if err := os.Rename(staged, out); err != nil {
			return "", err
		}
		return out, nil
	}
	prefs := filepath.Join(profile, "Default", "Preferences")
	if _, serr := os.Stat(prefs); serr != nil {
		if err := os.MkdirAll(filepath.Dir(prefs), 0o700); err != nil {
			return "", err
		}
		payload := []byte(`{"profile":{"default_content_setting_values":{"javascript":2}}}`)
		if err := os.WriteFile(prefs, payload, 0o600); err != nil {
			return "", err
		}
	}
	absOut, err := filepath.Abs(out)
	if err != nil {
		return "", err
	}
	uri, err := fileURI(source)
	if err != nil {
		return "", err
	}
	winW := max(1, min(int(math.Ceil(width)), maxViewBoxDim))
	winH := max(1, min(int(math.Ceil(height)), maxViewBoxDim))
	args := []string{
		binary,
		"--headless=new",
		"--password-store=basic",
		"--hide-scrollbars",
		"--disable-gpu",
		"--host-resolver-rules=MAP * ~NOTFOUND",
		"--no-proxy-server",
		"--user-data-dir=" + profile,
		fmt.Sprintf("--window-size=%d,%d", winW, winH),
		"--screenshot=" + absOut,
		uri,
	}
	res, err := r.Run(ctx, args, runner.RunOptions{Timeout: 60 * time.Second, Check: false})
	if err != nil {
		return "", err
	}
	info, statErr := os.Stat(out)
	if res.ReturnCode != 0 || statErr != nil || info.Size() == 0 {
		tail := runner.DiagnosticTail(res.Stderr, 300)
		return "", fmt.Errorf("%s failed to render %s (exit %d): %s", filepath.Base(binary), filepath.Base(source), res.ReturnCode, tail)
	}
	return out, nil
}
