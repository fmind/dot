//go:build !linux

package doctor

import (
	"context"

	"github.com/fmind/dot/dot/internal/app"
)

func systemdResults(_ context.Context, _ *app.State) ([]CheckResult, error) {
	return []CheckResult{{Name: "systemd-user", Status: "skip", Details: "systemd not applicable on this platform", Condition: "skipped"}}, nil
}
