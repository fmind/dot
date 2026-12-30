package secret

import (
	"context"
	"io"
	"os"
	"sync"

	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/runctx"
)

// promptPasswordWithCancel restores terminal echo and exits only while blocked inside ReadPassword,
// guaranteeing no async exit can fire after prompting returns during atomic file writes.
func promptPasswordWithCancel(ctx context.Context, stdin io.Reader, stderr io.Writer, onExit func(int)) func(string) (string, error) {
	return promptPasswordWithCancelReader(ctx, stdin, stderr, onExit, term.ReadPassword)
}

func promptPasswordWithCancelReader(
	ctx context.Context,
	stdin io.Reader,
	stderr io.Writer,
	onExit func(int),
	readPassword func(int) ([]byte, error),
) func(string) (string, error) {
	if onExit == nil {
		onExit = os.Exit
	}
	return func(prompt string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		fd := -1
		if stdin == nil {
			fd = int(os.Stdin.Fd())
		} else if f, ok := stdin.(*os.File); ok {
			fd = int(f.Fd())
		}
		var savedTerm *term.State
		if term.IsTerminal(fd) {
			savedTerm, _ = term.GetState(fd)
		}
		// Write the prompt synchronously before launching the cancel watcher so stderr writes never race.
		_, _ = io.WriteString(stderr, prompt)
		var mu sync.Mutex
		canceled := false
		finished := false
		promptDone := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			select {
			case <-ctx.Done():
				mu.Lock()
				if finished {
					mu.Unlock()
					return
				}
				canceled = true
				if savedTerm != nil {
					_ = term.Restore(fd, savedTerm)
					_, _ = io.WriteString(stderr, "\n")
				}
				if code, msg, ok := runctx.ExitCodeForSignal(ctx); ok {
					_, _ = io.WriteString(stderr, msg)
					mu.Unlock()
					onExit(code)
					return
				}
				_, _ = io.WriteString(stderr, "Cancelled.\n")
				mu.Unlock()
				onExit(130)
			case <-promptDone:
			}
		})
		b, err := readPassword(fd)
		mu.Lock()
		finished = true
		mu.Unlock()
		close(promptDone)
		wg.Wait()
		mu.Lock()
		if !canceled {
			_, _ = io.WriteString(stderr, "\n")
		}
		mu.Unlock()
		return string(b), err
	}
}
