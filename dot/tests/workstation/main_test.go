package workstation_test

import (
	"os"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testkit.Cleanup()
	os.Exit(code)
}
