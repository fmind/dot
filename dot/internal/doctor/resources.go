package doctor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/runner"
)

var vmStatPageSizeRe = regexp.MustCompile(`page size of (\d+) bytes`)

// ParseMemInfoBytes extracts MemAvailable in bytes from Linux /proc/meminfo output.
func ParseMemInfoBytes(data []byte) (uint64, bool) {
	for line := range strings.SplitSeq(string(data), "\n") {
		if after, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
			fields := strings.Fields(after)
			if len(fields) >= 1 {
				if kb, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
					return kb * 1024, true
				}
			}
		}
	}
	return 0, false
}

// ParseVMStatBytes computes reclaimable free memory in bytes from macOS vm_stat output.
func ParseVMStatBytes(text string) (uint64, bool) {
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

func diskResults(home string) []CheckResult {
	cwd, _ := os.Getwd()
	candidates := []string{cwd, home, "/var/tmp", os.TempDir()}
	seen := make(map[string]struct{})
	var devOrder []uint64
	members := make(map[uint64][]string)
	freeByDev := make(map[uint64]uint64)
	var results []CheckResult
	for _, cand := range candidates {
		if cand == "" {
			continue
		}
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			results = append(results, CheckResult{Name: "disk", Status: "warn", Details: fmt.Sprintf("inaccessible path: %v", err), Path: cand, Condition: "unknown"})
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			continue
		}
		seen[resolved] = struct{}{}
		dev, free, err := diskFreeBytes(resolved)
		if err != nil {
			results = append(results, CheckResult{Name: "disk", Status: "warn", Details: fmt.Sprintf("disk usage unavailable: %v", err), Path: resolved, Condition: "unknown"})
			continue
		}
		if _, exists := members[dev]; !exists {
			devOrder = append(devOrder, dev)
			members[dev] = []string{resolved}
			freeByDev[dev] = free
		} else {
			members[dev] = append(members[dev], resolved)
		}
	}
	for _, dev := range devOrder {
		paths := members[dev]
		freeGiB := float64(freeByDev[dev]) / float64(giB)
		st := "pass"
		cond := "healthy"
		if freeGiB < diskFailGiB {
			st = "fail"
			cond = "low"
		} else if freeGiB < diskWarnGiB {
			st = "warn"
			cond = "low"
		}
		results = append(results, CheckResult{Name: "disk", Status: st, Details: fmt.Sprintf("%.1f GiB free", freeGiB), Path: strings.Join(paths, ", "), Condition: cond})
	}
	return results
}

func headroomResults(ctx context.Context, home string, r runner.Runner) []CheckResult {
	results := diskResults(home)
	avail, ok := availableMemoryBytes(ctx, r)
	if !ok {
		return append(results, CheckResult{Name: "memory", Status: "warn", Details: "available memory unknown on this platform", Condition: "unknown"})
	}
	gibs := float64(avail) / float64(giB)
	st := "pass"
	cond := "healthy"
	if gibs < memoryFailGiB {
		st = "fail"
		cond = "low"
	}
	return append(results, CheckResult{Name: "memory", Status: st, Details: fmt.Sprintf("%.1f GiB available", gibs), Condition: cond})
}
