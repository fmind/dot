package workstation_test

import (
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestMain(m *testing.M) {
	testkit.RunStubIfRequested(map[string]testkit.StubFunc{
		"bootstrap-tool":      stubBootstrapTool,
		"bootstrap-curl-file": stubBootstrapCurlFile,
		"task-tool":           stubTaskTool,
	})
	defer testkit.Cleanup()
	m.Run()
}
