//go:build darwin

package doctor

import (
	"context"
	"time"

	"github.com/fmind/dot/dot/internal/runner"
)

func availableMemoryBytes(ctx context.Context, r runner.Runner) (uint64, bool) {
	res, err := r.Run(ctx, []string{"/usr/bin/vm_stat"}, runner.RunOptions{Timeout: 5 * time.Second})
	if err != nil || res.ReturnCode != 0 {
		return 0, false
	}
	return ParseVMStatBytes(res.Stdout)
}
