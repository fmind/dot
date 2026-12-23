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

const recordScript = "skills/diagrams-as-code/references/recording/scripts/record.py"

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
	env := []string{"HOME=" + realHome, "PATH=" + binDir, "SECRET_LEAK=must-not-appear"}
	res := testkit.RunPythonScript(t, recordScript, testkit.RunOpts{Env: env}, font, tape)
	if res.ExitCode != 0 {
		t.Fatalf("record.py failed: %+v", res)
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
	if r := testkit.RunPythonScript(t, recordScript, testkit.RunOpts{}, filepath.Join(tmp, "missing.ttf"), tape); r.ExitCode == 0 || !strings.Contains(r.Stderr, "Font file") {
		t.Fatalf("missing font unexpected: %+v", r)
	}
	font := writeFile(t, tmp, "Mono.ttf", "ttf")
	emptyBin := filepath.Join(tmp, "empty")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := testkit.RunPythonScript(t, recordScript, testkit.RunOpts{Env: []string{"HOME=" + tmp, "PATH=" + emptyBin}}, font, tape); r.ExitCode == 0 || !strings.Contains(r.Stderr, "Missing required tool") {
		t.Fatalf("missing tools unexpected: %+v", r)
	}
	if r := testkit.RunPythonScript(t, recordScript, testkit.RunOpts{}, "--validate-timeout", "0", font, tape); r.ExitCode == 0 || !strings.Contains(r.Stderr, "timeout") {
		t.Fatalf("bad validate-timeout unexpected: %+v", r)
	}
	if r := testkit.RunPythonScript(t, recordScript, testkit.RunOpts{}, "--timeout", "-1", font, tape); r.ExitCode == 0 || !strings.Contains(r.Stderr, "timeout") {
		t.Fatalf("bad timeout unexpected: %+v", r)
	}
}
