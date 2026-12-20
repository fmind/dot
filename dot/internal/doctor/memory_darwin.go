//go:build darwin

package doctor

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var vmStatPageSizeRe = regexp.MustCompile(`page size of (\d+) bytes`)

func availableMemoryBytes() (uint64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/vm_stat").Output()
	if err != nil {
		return 0, false
	}
	text := string(out)
	m := vmStatPageSizeRe.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	pageSize, err := strconv.ParseUint(m[1], 10, 64)
	if err != nil {
		return 0, false
	}
	var pages uint64
	matched := 0
	for line := range strings.SplitSeq(text, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Pages free", "Pages inactive", "Pages speculative":
			numStr := strings.TrimRight(strings.TrimSpace(v), ".")
			n, err := strconv.ParseUint(numStr, 10, 64)
			if err != nil {
				return 0, false
			}
			pages += n
			matched++
		}
	}
	if matched == 0 {
		return 0, false
	}
	return pages * pageSize, true
}
