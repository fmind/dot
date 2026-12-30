// Command dot-ops runs repository maintenance mutators for fmind/dot.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	os.Exit(runMain())
}

func runMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "dot-ops: %v\n", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return usageError()
	}
	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	switch args[0] {
	case "sync-guides":
		if len(args) != 1 {
			return errors.New("usage: dot-ops sync-guides")
		}
		return syncGuides(root, out)
	case "sync-pins":
		if len(args) != 1 {
			return errors.New("usage: dot-ops sync-pins")
		}
		return syncPins(ctx, root, out)
	case "sync-global-lock":
		bump := false
		switch len(args) {
		case 1:
		case 2:
			if args[1] != "--bump" {
				return errors.New("usage: dot-ops sync-global-lock [--bump]")
			}
			bump = true
		default:
			return errors.New("usage: dot-ops sync-global-lock [--bump]")
		}
		return syncGlobalLock(ctx, root, bump, out)
	case "sync-theme-pin":
		if len(args) != 1 {
			return errors.New("usage: dot-ops sync-theme-pin")
		}
		return syncThemePin(ctx, root, out)
	default:
		return usageError()
	}
}

func usageError() error {
	return errors.New("usage: dot-ops <sync-guides|sync-pins|sync-global-lock [--bump]|sync-theme-pin>")
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		_, hasMise := os.Stat(filepath.Join(dir, "mise.toml"))
		_, hasDotMod := os.Stat(filepath.Join(dir, "dot", "go.mod"))
		if hasMise == nil && hasDotMod == nil {
			if resolved, rerr := filepath.EvalSymlinks(dir); rerr == nil {
				return resolved, nil
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("could not locate fmind/dot repository root (mise.toml + dot/go.mod)")
		}
		dir = parent
	}
}
