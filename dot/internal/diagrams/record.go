package diagrams

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// RecordOptions configures `dot tool diagrams record`.
type RecordOptions struct {
	Font            string
	Tape            string
	ValidateTimeout int
	Timeout         int
	AsJSON          bool
}

func buildCleanEnv(home, pathEnv string) map[string]string {
	lang := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		lang = "en_US.UTF-8"
	}
	return map[string]string{
		"HOME":            home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"PATH":            pathEnv,
		"TERM":            "xterm-256color",
		"LANG":            lang,
		"TZ":              "UTC",
		"PS1":             "$ ",
		"HISTFILE":        os.DevNull,
	}
}

func copyRegularFile(src, dst string) error {
	//nolint:gosec // G304: caller validates src is a regular non-symlink font file.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	//nolint:gosec // G304: dst is inside a freshly created temp HOME fonts directory.
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func isRegularNonSymlink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular()
}

// RunRecord executes `dot tool diagrams record` inside an isolated temporary HOME.
func RunRecord(ctx context.Context, state *dotcli.State, opts RecordOptions) error {
	if opts.ValidateTimeout <= 0 || opts.Timeout <= 0 {
		return errs.NewUsage("--validate-timeout and --timeout must be > 0")
	}
	tape := opts.Tape
	if tape == "" {
		tape = "demo.tape"
	}
	if !isRegularNonSymlink(opts.Font) {
		return fmt.Errorf("font file not found or is a symlink: %s", opts.Font)
	}
	if !isRegularNonSymlink(tape) {
		return fmt.Errorf("tape file not found or is a symlink: %s", tape)
	}
	vhsBin, hasVHS := state.Runner.Which("vhs")
	ffmpegBin, hasFFmpeg := state.Runner.Which("ffmpeg")
	if !hasVHS || !hasFFmpeg {
		var missing []string
		if !hasVHS {
			missing = append(missing, "vhs")
		}
		if !hasFFmpeg {
			missing = append(missing, "ffmpeg")
		}
		return fmt.Errorf("missing required tool(s) on PATH: %s", strings.Join(missing, ", "))
	}
	var shims []string
	if strings.Contains(vhsBin, "mise/shims") {
		shims = append(shims, "vhs")
	}
	if strings.Contains(ffmpegBin, "mise/shims") {
		shims = append(shims, "ffmpeg")
	}
	if len(shims) > 0 {
		return fmt.Errorf("resolved mise shim(s) for %s; scrubbed HOME breaks shims (run via `mise exec -- dot tool diagrams record ...`)", strings.Join(shims, ", "))
	}
	pathDirs := []string{filepath.Dir(vhsBin), filepath.Dir(ffmpegBin)}
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if entry != "" && !slices.Contains(pathDirs, entry) {
			pathDirs = append(pathDirs, entry)
		}
	}
	cleanPath := strings.Join(pathDirs, string(os.PathListSeparator))
	tmpHome, err := os.MkdirTemp("", "vhs-home-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpHome) }()
	fontsSub := filepath.Join(".local", "share", "fonts")
	if runtime.GOOS == "darwin" {
		fontsSub = filepath.Join("Library", "Fonts")
	}
	fontsDir := filepath.Join(tmpHome, fontsSub)
	if err := os.MkdirAll(fontsDir, 0o750); err != nil {
		return err
	}
	if err := copyRegularFile(opts.Font, filepath.Join(fontsDir, filepath.Base(opts.Font))); err != nil {
		return err
	}
	env := buildCleanEnv(tmpHome, cleanPath)
	if err := runVHSTape(ctx, state.Runner, vhsBin, tape, env, opts.ValidateTimeout, opts.Timeout); err != nil {
		return err
	}
	if opts.AsJSON {
		return report.WriteJSON(state.Stdout, struct {
			Font      string `json:"font"`
			Tape      string `json:"tape"`
			Validated bool   `json:"validated"`
			Recorded  bool   `json:"recorded"`
		}{
			Font:      opts.Font,
			Tape:      tape,
			Validated: true,
			Recorded:  true,
		})
	}
	return nil
}

func runVHSTape(ctx context.Context, r runner.Runner, vhsBin, tape string, env map[string]string, validateTimeout, timeout int) error {
	absTape, err := filepath.Abs(tape)
	if err != nil {
		return err
	}
	if _, err := r.Run(ctx, []string{vhsBin, "validate", absTape}, runnerOpts(env, validateTimeout)); err != nil {
		return err
	}
	_, err = r.Run(ctx, []string{vhsBin, absTape}, runnerOpts(env, timeout))
	return err
}

func runnerOpts(env map[string]string, timeoutSec int) runnerOptions {
	return runnerOptions{
		Env:      env,
		ExactEnv: true,
		Timeout:  time.Duration(timeoutSec) * time.Second,
		Check:    true,
	}
}
