package skills_test

import (
	"os"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

var sharedGciCache string

func TestMain(m *testing.M) {
	if dir, err := os.MkdirTemp("", "dot-gci-cache-*"); err == nil {
		sharedGciCache = dir
		defer func() { _ = os.RemoveAll(dir) }()
	}
	defer testkit.Cleanup()
	m.Run()
}
