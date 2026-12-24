package tasks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/buildinfo"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runner"
)

var shippedBinaries = []string{"dot", "with-secret"}

// BuildBinaries compiles static, stamped dot and with-secret binaries under dot/dist/.
func BuildBinaries(ctx context.Context, root string, r runner.Runner) error {
	dotDir := filepath.Join(root, "dot")
	ver := "dev"
	res, err := r.Run(ctx, []string{"git", "describe", "--tags", "--abbrev=0", "--match", "v*"}, runner.RunOptions{
		Dir:      root,
		UnsetEnv: runner.LocalGitEnvVars(),
		Timeout:  15 * time.Second,
		Check:    false,
	})
	if err != nil {
		return err
	}
	if res.ReturnCode == 0 {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(res.Stdout), "v"); trimmed != "" {
			ver = trimmed
		}
	}
	digest, err := buildinfo.ComputeSourceDigest(dotDir)
	if err != nil {
		return err
	}
	ldflags, err := buildinfo.LDFlags(ver, digest)
	if err != nil {
		return err
	}
	distDir := filepath.Join(dotDir, "dist")
	if err := os.MkdirAll(distDir, 0o750); err != nil {
		return err
	}
	for _, name := range shippedBinaries {
		if _, err := r.Run(ctx, []string{
			"go", "build", "-trimpath", "-ldflags", ldflags, "-o", filepath.Join("dist", name), "./cmd/" + name,
		}, runner.RunOptions{
			Dir:     dotDir,
			Env:     map[string]string{"CGO_ENABLED": "0"},
			Timeout: 180 * time.Second,
			Check:   true,
		}); err != nil {
			return err
		}
	}
	return nil
}

// DeployBinaries atomically installs built dot and with-secret binaries into ~/.local/bin.
func DeployBinaries(root, home string) error {
	resolvedHome, err := fsx.ResolveHome(home)
	if err != nil {
		return err
	}
	binDir := filepath.Join(resolvedHome, ".local", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil { //nolint:gosec // G301: user-space bin directory
		return err
	}
	distRoot, err := os.OpenRoot(filepath.Join(root, "dot", "dist"))
	if err != nil {
		return fmt.Errorf("open built dist dir: %w", err)
	}
	defer func() { _ = distRoot.Close() }()
	for _, name := range shippedBinaries {
		data, err := distRoot.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read built %s: %w", name, err)
		}
		dst := filepath.Join(binDir, name)
		if err := fsx.WriteAtomicFile(dst, data, 0o755); err != nil {
			return fmt.Errorf("deploy %s: %w", name, err)
		}
	}
	return nil
}
