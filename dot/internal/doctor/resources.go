package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

// CacheUsage records disk usage for one cache or tool directory.
type CacheUsage struct {
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	Human   string `json:"human"`
	Path    string `json:"path,omitempty"`
	Details string `json:"details,omitempty"`
}

const (
	cacheProbeTimeout = 10 * time.Second
	dockerDFTimeout   = 30 * time.Second
)

func formatBytes(b int64) string {
	const unit = 1024.0
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	val := float64(b)
	for _, suf := range []string{"KiB", "MiB", "GiB", "TiB"} {
		val /= unit
		if val < unit || suf == "TiB" {
			return fmt.Sprintf("%.1f %s", val, suf)
		}
	}
	return fmt.Sprintf("%d B", b)
}

func dirSizeBytes(ctx context.Context, root string) (int64, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return info.Size(), nil
	}
	var total int64
	err = filepath.WalkDir(root, func(_ string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil //nolint:nilerr // skip unreadable cache entries gracefully
		}
		if d.Type()&fs.ModeSymlink != 0 || d.IsDir() {
			return nil
		}
		fi, infoErr := d.Info()
		if infoErr != nil || !fi.Mode().IsRegular() {
			return nil //nolint:nilerr // skip vanished or special cache files
		}
		total += fi.Size()
		return nil
	})
	return total, err
}

func effectiveProbeTimeout(override, fallback time.Duration) time.Duration {
	if override > 0 {
		return override
	}
	return fallback
}

func queryGoCacheDirs(ctx context.Context, r runner.Runner, timeout time.Duration) (modCache, buildCache string, err error) {
	if _, ok := r.Which("go"); !ok {
		return "", "", nil
	}
	res, runErr := r.Run(ctx, []string{"go", "env", "GOMODCACHE", "GOCACHE"}, runner.RunOptions{Timeout: effectiveProbeTimeout(timeout, cacheProbeTimeout), Check: false})
	if cerr := runner.CanceledErr(ctx, runErr); cerr != nil {
		return "", "", cerr
	}
	if runErr != nil || res.ReturnCode != 0 {
		return "", "", nil //nolint:nilerr // fall back to default Go cache dirs when go env fails
	}
	lines := strings.Split(strings.TrimRight(res.Stdout, "\r\n"), "\n")
	if len(lines) != 2 {
		return "", "", nil
	}
	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), nil
}

func resolveGoCacheDirs(ctx context.Context, r runner.Runner, home string, timeout time.Duration) (modCache, buildCache string, err error) {
	modCache = strings.TrimSpace(os.Getenv("GOMODCACHE"))
	buildCache = strings.TrimSpace(os.Getenv("GOCACHE"))
	if modCache == "" || buildCache == "" {
		qMod, qBuild, qerr := queryGoCacheDirs(ctx, r, timeout)
		if qerr != nil {
			return "", "", qerr
		}
		if modCache == "" {
			modCache = qMod
		}
		if buildCache == "" {
			buildCache = qBuild
		}
	}
	if modCache == "" {
		modCache = filepath.Join(home, "go", "pkg", "mod")
	}
	if buildCache == "" {
		buildCache = filepath.Join(home, ".cache", "go-build")
	}
	return modCache, buildCache, nil
}

func inspectDirCache(ctx context.Context, name, home, p string) ([]CacheUsage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p == "" {
		return nil, nil
	}
	disp := report.DisplayPathInHome(p, home)
	size, err := dirSizeBytes(ctx, p)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
		if os.IsNotExist(err) {
			return []CacheUsage{{Name: name, Bytes: 0, Human: "0 B", Path: disp, Details: "absent"}}, nil
		}
		return []CacheUsage{{Name: name, Bytes: 0, Human: "?", Path: disp, Details: err.Error()}}, nil
	}
	return []CacheUsage{{Name: name, Bytes: size, Human: formatBytes(size), Path: disp}}, nil
}

func dockerCacheUsage(ctx context.Context, r runner.Runner, timeout time.Duration) ([]CacheUsage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, ok := r.Which("docker")
	if !ok {
		return nil, nil
	}
	res, err := r.Run(ctx, []string{p, "system", "df", "--format", "{{.Type}}\t{{.Size}}\t{{.Reclaimable}}"}, runner.RunOptions{Timeout: effectiveProbeTimeout(timeout, dockerDFTimeout), Check: false})
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return nil, cerr
		}
	}
	if err != nil || res.ReturnCode != 0 {
		detail := "daemon unavailable"
		if err != nil {
			if _, isTimeout := errors.AsType[*errs.TimeoutError](err); isTimeout || errors.Is(err, context.DeadlineExceeded) {
				detail = "timed out"
			}
		}
		return []CacheUsage{{Name: "docker", Bytes: 0, Human: "?", Details: detail}}, nil
	}
	var out []CacheUsage
	for line := range strings.SplitSeq(strings.TrimSpace(res.Stdout), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		detail := ""
		if len(parts) >= 3 && parts[2] != "" {
			detail = "reclaimable " + parts[2]
		}
		out = append(out, CacheUsage{
			Name:    "docker-" + strings.ToLower(strings.ReplaceAll(parts[0], " ", "-")),
			Human:   parts[1],
			Details: detail,
		})
	}
	return out, nil
}

func countPrunableMiseTools(ctx context.Context, r runner.Runner, timeout time.Duration) (int, error) {
	p, ok := r.Which("mise")
	if !ok {
		return 0, nil
	}
	res, err := r.Run(ctx, []string{p, "ls", "--prunable"}, runner.RunOptions{Timeout: effectiveProbeTimeout(timeout, cacheProbeTimeout), Check: false})
	if cerr := runner.CanceledErr(ctx, err); cerr != nil {
		return 0, cerr
	}
	if err != nil || res.ReturnCode != 0 {
		return 0, nil //nolint:nilerr // optional diagnostic count falls back to 0 on mise error
	}
	count := 0
	for line := range strings.SplitSeq(res.Stdout, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count, nil
}

func countAgySessions(home string) int {
	entries, err := os.ReadDir(filepath.Join(home, ".gemini", "antigravity-cli", "brain"))
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if e.IsDir() {
			count++
		}
	}
	return count
}

func cacheDetails(ctx context.Context, home string, r runner.Runner, timeout time.Duration) ([]CacheUsage, error) {
	modCache, buildCache, err := resolveGoCacheDirs(ctx, r, home, timeout)
	if err != nil {
		return nil, err
	}
	probes := []func(context.Context) ([]CacheUsage, error){
		func(c context.Context) ([]CacheUsage, error) {
			return inspectDirCache(c, "go-mod-cache", home, modCache)
		},
		func(c context.Context) ([]CacheUsage, error) {
			return inspectDirCache(c, "go-build-cache", home, buildCache)
		},
		func(c context.Context) ([]CacheUsage, error) {
			return inspectDirCache(c, "uv-cache", home, fsx.EnvPath("UV_CACHE_DIR", filepath.Join(home, ".cache", "uv"), home))
		},
		func(c context.Context) ([]CacheUsage, error) {
			base := fsx.EnvPath("MISE_DATA_DIR", filepath.Join(home, ".local", "share", "mise"), home)
			items, err := inspectDirCache(c, "mise-installs", home, filepath.Join(base, "installs"))
			if err != nil || len(items) == 0 {
				return items, err
			}
			n, perr := countPrunableMiseTools(c, r, timeout)
			if perr != nil {
				return nil, perr
			}
			if n > 0 && items[0].Details == "" {
				items[0].Details = fmt.Sprintf("%d prunable", n)
			}
			return items, nil
		},
		func(c context.Context) ([]CacheUsage, error) {
			items, err := inspectDirCache(c, "agy-data", home, filepath.Join(home, ".gemini", "antigravity-cli"))
			if err != nil || len(items) == 0 {
				return items, err
			}
			if n := countAgySessions(home); n > 0 && items[0].Details == "" {
				items[0].Details = fmt.Sprintf("%d sessions", n)
			}
			return items, nil
		},
		func(c context.Context) ([]CacheUsage, error) { return dockerCacheUsage(c, r, timeout) },
	}
	results, err := runner.RunParallel(ctx, len(probes), probes, func(c context.Context, fn func(context.Context) ([]CacheUsage, error)) ([]CacheUsage, error) {
		return fn(c)
	})
	if err != nil {
		return nil, err
	}
	var out []CacheUsage
	for _, group := range results {
		out = append(out, group...)
	}
	return out, nil
}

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

func headroomResults(ctx context.Context, home string, r runner.Runner, timeout time.Duration) ([]CheckResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := diskResults(home)
	avail, ok := availableMemoryBytes(ctx, r, timeout)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !ok {
		return append(results, CheckResult{Name: "memory", Status: "warn", Details: "available memory unknown on this platform", Condition: "unknown"}), nil
	}
	gibs := float64(avail) / float64(giB)
	st := "pass"
	cond := "healthy"
	if gibs < memoryFailGiB {
		st = "fail"
		cond = "low"
	}
	return append(results, CheckResult{Name: "memory", Status: st, Details: fmt.Sprintf("%.1f GiB available", gibs), Condition: cond}), nil
}
