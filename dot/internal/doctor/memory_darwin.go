//go:build darwin

package doctor

import (
	"context"
	"time"

	"github.com/fmind/dot/dot/internal/runner"
)

func availableMemoryBytes(ctx context.Context, r runner.Runner, timeout time.Duration) (uint64, bool) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	res, err := r.Run(ctx, []string{"/usr/bin/vm_stat"}, runner.RunOptions{Timeout: timeout})
	if err != nil || res.ReturnCode != 0 {
		return 0, false
	}
	return ParseVMStatBytes(res.Stdout)
}
