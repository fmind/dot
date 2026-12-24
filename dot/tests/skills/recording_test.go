package skills_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/fmind/dot/dot/internal/testkit"
)

func TestRecordTapeValidatesThenRecordsInCleanHome(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	binDir := filepath.Join(tmp, "bin")
	logPath := filepath.Join(tmp, "vhs-calls.jsonl")
	py := testkit.RequireNativeBinary(t, "python3")
	vhs := fmt.Sprintf(`#!%s
import json, os, sys
from pathlib import Path
with Path(%q).open("a") as f:
    f.write(json.dumps({
        "args": sys.argv[1:],
        "home": os.environ.get("HOME"),
        "lang": os.environ.get("LANG"),
        "histfile": os.environ.get("HISTFILE"),
        "leak": os.environ.get("SECRET_LEAK"),
        "keys": sorted(os.environ.keys()),
    }) + "\n")
`, py, logPath)
	testkit.WriteExecutable(t, filepath.Join(binDir, "vhs"), vhs, 0o755)
	testkit.WriteExecutable(t, filepath.Join(binDir, "ffmpeg"), "#!/bin/sh\nexit 0\n", 0o755)
	font := writeFile(t, tmp, "Mono.ttf", "ttf")
	tape := writeFile(t, tmp, "demo.tape", "Output demo.gif\n")
	realHome := filepath.Join(tmp, "real-home")
	if err := os.MkdirAll(realHome, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + realHome, "PATH=" + binDir, "NO_COLOR=1", "SECRET_LEAK=must-not-appear"}
	res := testkit.Run(t, testkit.RunOpts{Env: env}, testkit.DotBinary(t), "tool", "diagrams", "record", font, tape)
	if res.ExitCode != 0 {
		t.Fatalf("dot tool diagrams record failed: %+v", res)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	var calls []struct {
		Args     []string `json:"args"`
		Home     string   `json:"home"`
		Lang     string   `json:"lang"`
		Histfile string   `json:"histfile"`
		Leak     *string  `json:"leak"`
		Keys     []string `json:"keys"`
	}
	for _, line := range splitLines(string(data)) {
		if line == "" {
			continue
		}
		var c struct {
			Args     []string `json:"args"`
			Home     string   `json:"home"`
			Lang     string   `json:"lang"`
			Histfile string   `json:"histfile"`
			Leak     *string  `json:"leak"`
			Keys     []string `json:"keys"`
		}
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		calls = append(calls, c)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 vhs calls, got %d: %+v", len(calls), calls)
	}
	if diff := cmp.Diff([][]string{{"validate", tape}, {tape}}, [][]string{calls[0].Args, calls[1].Args}); diff != "" {
		t.Fatalf("vhs calls mismatch (-want +got):\n%s", diff)
	}
	wantLang := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		wantLang = "en_US.UTF-8"
	}
	wantKeys := []string{"HISTFILE", "HOME", "LANG", "PATH", "PS1", "TERM", "TZ", "XDG_CACHE_HOME", "XDG_CONFIG_HOME"}
	for _, c := range calls {
		gotKeys := c.Keys
		if runtime.GOOS == "darwin" {
			gotKeys = slices.DeleteFunc(slices.Clone(gotKeys), func(k string) bool {
				return k == "__CF_USER_TEXT_ENCODING"
			})
		}
		if c.Leak != nil || c.Home == realHome || c.Histfile != os.DevNull || c.Lang != wantLang {
			t.Fatalf("env not scrubbed properly: %+v", c)
		}
		if diff := cmp.Diff(wantKeys, gotKeys); diff != "" {
			t.Fatalf("env keys mismatch (-want +got):\n%s", diff)
		}
	}
}

func TestRecordTapeFailsOnMissingFontToolsOrBadTimeouts(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	tape := writeFile(t, tmp, "demo.tape", "Output demo.gif\n")
	dot := testkit.DotBinary(t)
	baseEnv := testkit.BaseEnv(t, tmp)
	if r := testkit.Run(t, testkit.RunOpts{Env: baseEnv}, dot, "tool", "diagrams", "record", filepath.Join(tmp, "missing.ttf"), tape); r.ExitCode == 0 || !strings.Contains(strings.ToLower(r.Stderr), "font file") {
		t.Fatalf("missing font unexpected: %+v", r)
	}
	font := writeFile(t, tmp, "Mono.ttf", "ttf")
	emptyBin := filepath.Join(tmp, "empty")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: []string{"HOME=" + tmp, "PATH=" + emptyBin, "NO_COLOR=1"}}, dot, "tool", "diagrams", "record", font, tape); r.ExitCode == 0 || !strings.Contains(strings.ToLower(r.Stderr), "missing required tool") {
		t.Fatalf("missing tools unexpected: %+v", r)
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: baseEnv}, dot, "tool", "diagrams", "record", "--validate-timeout", "0", font, tape); r.ExitCode != 2 || !strings.Contains(r.Stderr, "timeout") {
		t.Fatalf("bad validate-timeout unexpected: %+v", r)
	}
	if r := testkit.Run(t, testkit.RunOpts{Env: baseEnv}, dot, "tool", "diagrams", "record", "--timeout", "-1", font, tape); r.ExitCode != 2 || !strings.Contains(r.Stderr, "timeout") {
		t.Fatalf("bad timeout unexpected: %+v", r)
	}
}
