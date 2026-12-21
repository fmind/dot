//go:build darwin

package doctor

import (
	"context"
	"os/exec"
	"time"
)

func availableMemoryBytes() (uint64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/vm_stat").Output()
	if err != nil {
		return 0, false
	}
	return ParseVMStatBytes(string(out))
}
