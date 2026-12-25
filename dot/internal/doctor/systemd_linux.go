//go:build linux

package doctor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/runner"
)

const systemdTimeout = 10 * time.Second

// ParseSystemdFailedUnits extracts non-scope unit names from `systemctl --user --failed --no-legend --plain` output.
func ParseSystemdFailedUnits(stdout string) []string {
	var units []string
	for line := range strings.SplitSeq(stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasSuffix(fields[0], ".scope") {
			continue
		}
		units = append(units, fields[0])
	}
	return units
}

func systemdResults(ctx context.Context, s *app.State) ([]CheckResult, error) {
	p, ok := s.Runner.Which("systemctl")
	if !ok {
		return []CheckResult{{Name: "systemd-user", Status: "skip", Details: "systemctl not installed", Condition: "skipped"}}, nil
	}
	res, errMsg, cerr := probeCmd(ctx, s, []string{p, "--user", "--failed", "--no-legend", "--plain", "--full", "--type=service,timer,socket,path"}, min(probeTimeoutFor(s), systemdTimeout))
	if cerr != nil {
		return nil, cerr
	}
	if errMsg != "" {
		return []CheckResult{{Name: "systemd-user", Status: "skip", Details: "user bus probe " + errMsg, Condition: "skipped"}}, nil
	}
	if res.ReturnCode != 0 {
		detail := runner.DiagnosticLine(res.Stderr, 160)
		if detail == "" {
			detail = fmt.Sprintf("exit %d", res.ReturnCode)
		}
		return []CheckResult{{Name: "systemd-user", Status: "skip", Details: "user systemd unavailable (" + detail + ")", Condition: "skipped"}}, nil
	}
	units := ParseSystemdFailedUnits(res.Stdout)
	if len(units) == 0 {
		return []CheckResult{{Name: "systemd-user", Status: "pass", Details: "no failed user units", Path: p, Condition: "healthy"}}, nil
	}
	return []CheckResult{{
		Name:      "systemd-user",
		Status:    "fail",
		Details:   fmt.Sprintf("%d failed unit(s): %s", len(units), strings.Join(units, ", ")),
		Path:      p,
		Condition: "failed",
	}}, nil
}
