package secret

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestPromptPasswordWithCancelReader(t *testing.T) {
	t.Parallel()

	t.Run("normal read", func(t *testing.T) {
		t.Parallel()
		var errBuf bytes.Buffer
		exited := false
		prompt := promptPasswordWithCancelReader(t.Context(), strings.NewReader(""), &errBuf, func(int) {
			exited = true
		}, func(int) ([]byte, error) {
			return []byte("top-secret"), nil
		})
		got, err := prompt("Enter secret: ")
		if err != nil || got != "top-secret" {
			t.Fatalf("prompt = (%q, %v), want (%q, nil)", got, err, "top-secret")
		}
		if exited {
			t.Fatal("onExit should not fire on normal password read")
		}
		if errBuf.String() != "Enter secret: \n" {
			t.Fatalf("stderr = %q, want %q", errBuf.String(), "Enter secret: \n")
		}
	})

	t.Run("pre-canceled context", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		var errBuf bytes.Buffer
		calledReader := false
		prompt := promptPasswordWithCancelReader(ctx, strings.NewReader(""), &errBuf, func(int) {
			t.Error("onExit should not fire on pre-canceled context")
		}, func(int) ([]byte, error) {
			calledReader = true
			return nil, nil
		})
		if _, err := prompt("Enter secret: "); err == nil {
			t.Fatal("expected context error")
		}
		if calledReader || errBuf.Len() != 0 {
			t.Fatalf("pre-canceled prompt should not read or write stderr: called=%v stderr=%q", calledReader, errBuf.String())
		}
	})

	t.Run("cancel while reading without race", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		var errBuf bytes.Buffer
		entered := make(chan struct{})
		release := make(chan struct{})
		exitCode := make(chan int, 1)

		prompt := promptPasswordWithCancelReader(ctx, strings.NewReader(""), &errBuf, func(code int) {
			exitCode <- code
			close(release)
		}, func(int) ([]byte, error) {
			close(entered)
			<-release
			return nil, context.Canceled
		})

		done := make(chan error, 1)
		go func() {
			_, err := prompt("Enter secret: ")
			done <- err
		}()

		<-entered
		cancel()
		code := <-exitCode
		err := <-done
		if code != 130 {
			t.Fatalf("exit code = %d, want 130", code)
		}
		if err == nil {
			t.Fatal("expected error after cancellation")
		}
		if got := errBuf.String(); !strings.Contains(got, "Enter secret: ") || !strings.Contains(got, "Cancelled.\n") {
			t.Fatalf("stderr = %q, want prompt and Cancelled.", got)
		}
	})
}
