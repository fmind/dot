//go:build linux

package doctor_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/doctor"
)

func TestParseSystemdFailedUnits(t *testing.T) {
	t.Parallel()
	out := "app-com.google.Chrome-1234.scope loaded failed failed Chrome\ndemo-a.service loaded failed failed Sample unit A\ndemo-b.service loaded failed failed Sample unit B\n\n"
	got := doctor.ParseSystemdFailedUnits(out)
	want := []string{"demo-a.service", "demo-b.service"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("ParseSystemdFailedUnits mismatch (-want +got):\n%s", diff)
	}
	if empty := doctor.ParseSystemdFailedUnits("\n  \n"); len(empty) != 0 {
		t.Fatalf("expected empty slice, got %v", empty)
	}
}
