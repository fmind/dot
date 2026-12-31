// Command dot-ops runs repository maintenance mutators for fmind/dot.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/fmind/dot/dot/internal/repoops"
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
	root, err := repoops.FindRepoRoot()
	if err != nil {
		return err
	}
	switch args[0] {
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
	case "sync-guides":
		if len(args) != 1 {
			return errors.New("usage: dot-ops sync-guides")
		}
		return syncGuides(root, out)
	default:
		return usageError()
	}
}

func usageError() error {
	return errors.New("usage: dot-ops <sync-global-lock [--bump]|sync-guides>")
}
