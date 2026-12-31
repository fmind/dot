package workstation_test

import (
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	defer testkit.Cleanup()
	m.Run()
}
