//go:build linux

package doctor

import (
	"context"
	"os"

	"github.com/fmind/dot/dot/internal/runner"
)

func availableMemoryBytes(_ context.Context, _ runner.Runner) (uint64, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	return ParseMemInfoBytes(data)
}
