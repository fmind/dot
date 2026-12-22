package testkit

import (
	"sync"
	"testing"

	"golang.org/x/sync/semaphore"
)

// heavySem bounds concurrent heavy subprocess tests (Chromium, Typst, Neovim, golangci-lint).
var (
	heavySem  = semaphore.NewWeighted(4)
	heavyMu   sync.Mutex
	heavyHeld = map[testing.TB]struct{}{}
)

// AcquireHeavy acquires a slot in the heavy-subprocess semaphore until the test completes.
// Calls from the same testing.TB are idempotent to prevent self-deadlock between a test and its helpers.
func AcquireHeavy(tb testing.TB) {
	tb.Helper()
	heavyMu.Lock()
	if _, ok := heavyHeld[tb]; ok {
		heavyMu.Unlock()
		return
	}
	heavyMu.Unlock()

	if err := heavySem.Acquire(tb.Context(), 1); err != nil {
		tb.Fatalf("acquire heavy semaphore: %v", err)
	}
	heavyMu.Lock()
	heavyHeld[tb] = struct{}{}
	heavyMu.Unlock()

	tb.Cleanup(func() {
		heavyMu.Lock()
		delete(heavyHeld, tb)
		heavyMu.Unlock()
		heavySem.Release(1)
	})
}
