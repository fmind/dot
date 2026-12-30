package skills_test

import (
	"os"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

var (
	sharedGciCache   string
	sharedTrivyCache string
)

func TestMain(m *testing.M) {
	testkit.RunStubIfRequested(map[string]testkit.StubFunc{
		"uv-to-ruff":      stubUVToRuff,
		"cloudrun-verify": stubCloudRunVerify,
	})
	if dir, err := os.MkdirTemp("", "dot-gci-cache-*"); err == nil {
		sharedGciCache = dir
		defer func() { _ = os.RemoveAll(dir) }()
	}
	if dir, err := os.MkdirTemp("", "dot-trivy-cache-*"); err == nil {
		sharedTrivyCache = dir
		defer func() { _ = os.RemoveAll(dir) }()
	}
	defer testkit.Cleanup()
	m.Run()
}
