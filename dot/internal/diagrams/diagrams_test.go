package diagrams_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/diagrams"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/testkit"
)

const cleanSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 420" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc><style>text { font-family: "Google Sans", sans-serif; font-size: 12px; }</style></svg>`

func TestCheckSVGAndGalleryAndRecord(t *testing.T) {
	t.Parallel()
	probs, w, h, ok := diagrams.CheckSVGText(cleanSVG, 960)
	if len(probs) != 0 || !ok || w != 960 || h != 420 {
		t.Fatalf("clean svg = (%v, %g, %g, %v)", probs, w, h, ok)
	}
	badProbs, bw, bh, bOK := diagrams.CheckSVGText(`<?xml-stylesheet href="x"?><svg/>`, 960)
	if len(badProbs) == 0 || bOK || bw != 0 || bh != 0 {
		t.Fatal("expected unsafe PI rejected")
	}
	shadowSVG := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:x="urn:x" viewBox="0 0 960 540" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc><rect width="10" height="10" x:style="" style="background:url(https://attacker.example/beacon)"/></svg>`
	if sProbs, _, _, _ := diagrams.CheckSVGText(shadowSVG, 960); !strings.Contains(strings.Join(sProbs, "\n"), "style attribute") {
		t.Fatalf("namespaced x:style shadowed real style attribute: %v", sProbs)
	}
	escMaskSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc><rect width="10" height="10" mask="\75 rl(https://attacker.example/beacon.png)"/></svg>`
	if eProbs, _, _, _ := diagrams.CheckSVGText(escMaskSVG, 960); len(eProbs) == 0 {
		t.Fatal("expected CSS-escaped presentation attribute mask to fail CheckSVGText")
	}
	imgSetMaskSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc><rect width="10" height="10" mask="image-set('https://attacker.example/beacon.png' 1x)"/></svg>`
	if iProbs, _, _, _ := diagrams.CheckSVGText(imgSetMaskSVG, 960); len(iProbs) == 0 {
		t.Fatal("expected image-set presentation attribute mask to fail CheckSVGText")
	}
	cleanPresSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 960 540" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc><rect width="10" height="10" mask="url(#m1)" fill="#174ea6" marker-end="url(#arrow)"/></svg>`
	if cProbs, _, _, _ := diagrams.CheckSVGText(cleanPresSVG, 960); len(cProbs) != 0 {
		t.Fatalf("clean presentation attributes must pass CheckSVGText, got %v", cProbs)
	}

	dir := t.TempDir()
	svgFile := filepath.Join(dir, "v1.svg")
	if err := os.WriteFile(svgFile, []byte(cleanSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	st := dotcli.New("", true, strings.NewReader(""), &out, &errBuf)
	if err := diagrams.RunCheckSVG(t.Context(), st, diagrams.SVGOptions{Files: []string{svgFile}, Width: 960}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ": ok") {
		t.Fatalf("unexpected check-svg output: %s", out.String())
	}
	if err := diagrams.RunCheckSVG(t.Context(), st, diagrams.SVGOptions{Files: []string{svgFile}, Width: -1}); err == nil {
		t.Fatal("expected negative width usage error")
	} else if _, ok := errors.AsType[*errs.UsageError](err); !ok {
		t.Fatalf("expected *errs.UsageError, got %T", err)
	}
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return "/fake/" + name, name == "google-chrome" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, context.Canceled
		},
	}
	if err := diagrams.RunCheckSVG(canceledCtx, st, diagrams.SVGOptions{Files: []string{svgFile}, Width: 960, RenderDir: filepath.Join(dir, "shots")}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected RunCheckSVG to abort with context.Canceled, got %v", err)
	}

	out.Reset()
	if err := diagrams.RunGallery(t.Context(), st, diagrams.GalleryOptions{Folder: dir, Title: "Test & Mark"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "gallery.html")); err != nil {
		t.Fatalf("gallery.html missing: %v", err)
	}

	// Record via FakeRunner.
	font := filepath.Join(dir, "Mono.ttf")
	tape := filepath.Join(dir, "demo.tape")
	_ = os.WriteFile(font, []byte("font"), 0o600)
	_ = os.WriteFile(tape, []byte("Output out.gif\n"), 0o600)
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"vhs": "/usr/local/bin/vhs", "ffmpeg": "/usr/local/bin/ffmpeg"},
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{}, nil
		},
	}
	if err := diagrams.RunRecord(t.Context(), st, diagrams.RecordOptions{Font: font, Tape: tape, ValidateTimeout: 5, Timeout: 10}); err != nil {
		t.Fatal(err)
	}
	if err := diagrams.RunRecord(t.Context(), st, diagrams.RecordOptions{Font: font, Tape: tape, ValidateTimeout: 0, Timeout: 10}); err == nil {
		t.Fatal("expected timeout usage error")
	}

	// JSON output modes across check-svg, gallery, and record.
	out.Reset()
	if err := diagrams.RunCheckSVG(t.Context(), st, diagrams.SVGOptions{Files: []string{svgFile}, Width: 960, AsJSON: true}); err != nil || !strings.Contains(out.String(), `"passed":true`) {
		t.Fatalf("check-svg json = (%q, %v)", out.String(), err)
	}
	out.Reset()
	if err := diagrams.RunGallery(t.Context(), st, diagrams.GalleryOptions{Folder: dir, Title: "JSON", AsJSON: true}); err != nil || !strings.Contains(out.String(), `"variants":["v1.svg"]`) {
		t.Fatalf("gallery json = (%q, %v)", out.String(), err)
	}
	out.Reset()
	if err := diagrams.RunRecord(t.Context(), st, diagrams.RecordOptions{Font: font, Tape: tape, ValidateTimeout: 5, Timeout: 10, AsJSON: true}); err != nil || !strings.Contains(out.String(), `"recorded":true`) {
		t.Fatalf("record json = (%q, %v)", out.String(), err)
	}

	// Oversized viewBox must be rejected before Chrome allocation.
	hugeSVG := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100000 100000" role="img" aria-labelledby="t d"><title id="t">T</title><desc id="d">D</desc></svg>`
	if _, _, _, ok := diagrams.CheckSVGText(hugeSVG, 0); ok {
		t.Fatal("expected oversized viewBox rejected")
	}

	// Multiline Chrome stderr keeps trailing root cause while redacting secrets.
	fakeChrome := testkit.WriteExecutable(t, filepath.Join(dir, "google-chrome"), "#!/bin/sh\n", 0o755)
	st.Runner = &testkit.FakeRunner{
		WhichFn: func(name string) (string, bool) { return fakeChrome, name == "google-chrome" },
		RunFn: func([]string, runner.RunOptions) (runner.CommandResult, error) {
			return runner.CommandResult{
				ReturnCode: 1,
				Stderr:     "[ERROR:dbus] noise warning\nFATAL: crash with Authorization: Bearer secretTok99\n",
			}, nil
		},
	}
	errBuf.Reset()
	err := diagrams.RunCheckSVG(t.Context(), st, diagrams.SVGOptions{Files: []string{svgFile}, Width: 960, RenderDir: filepath.Join(dir, "shots-fail")})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(errBuf.String(), "FATAL: crash") || strings.Contains(errBuf.String(), "secretTok99") {
		t.Fatalf("expected trailing redacted Chrome stderr, got err=%v stderr=%q", err, errBuf.String())
	}

	// A real directory whose name contains "symlink" must report directory error, not symlink rejection.
	symNamedDir := filepath.Join(dir, "symlink-docs")
	if err := os.Mkdir(symNamedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	err = diagrams.RunCheckSVG(t.Context(), st, diagrams.SVGOptions{Files: []string{symNamedDir}, Width: 960})
	if se, ok := errors.AsType[*errs.SilentExitError](err); !ok || se.ExitCode() != 1 || !strings.Contains(out.String(), "expected a file, got a directory") || strings.Contains(out.String(), "refusing symlinked SVG file") {
		t.Fatalf("directory named symlink-docs misclassified: err=%v out=%q", err, out.String())
	}
}

func TestRunRecordNormalizesDashTape(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	font := filepath.Join(dir, "Mono.ttf")
	if err := os.WriteFile(font, []byte("font"), 0o600); err != nil {
		t.Fatal(err)
	}
	dashTape := "-output.tape"
	if err := os.WriteFile(dashTape, []byte("Output out.gif\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seenArgs [][]string
	st := dotcli.New("", true, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	st.Runner = &testkit.FakeRunner{
		Bins: map[string]string{"vhs": "/usr/local/bin/vhs", "ffmpeg": "/usr/local/bin/ffmpeg"},
		RunFn: func(args []string, _ runner.RunOptions) (runner.CommandResult, error) {
			seenArgs = append(seenArgs, append([]string(nil), args...))
			return runner.CommandResult{}, nil
		},
	}
	if err := diagrams.RunRecord(t.Context(), st, diagrams.RecordOptions{Font: font, Tape: dashTape, ValidateTimeout: 5, Timeout: 10}); err != nil {
		t.Fatal(err)
	}
	if len(seenArgs) != 2 {
		t.Fatalf("expected 2 vhs invocations (validate + record), got %d: %v", len(seenArgs), seenArgs)
	}
	for _, call := range seenArgs {
		last := call[len(call)-1]
		if strings.HasPrefix(last, "-") {
			t.Fatalf("vhs invoked with leading-'-' tape argument: %v", call)
		}
	}
}

func FuzzCheckSVG(f *testing.F) {
	f.Add(cleanSVG)
	f.Add(`<!DOCTYPE svg [<!ENTITY x "y">]><svg/>`)
	f.Add(`<?xml-stylesheet type="text/xsl" href="x"?><svg/>`)
	f.Add(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><a href="javascript:alert(1)"/></svg>`)
	f.Add(`<svg>`)
	f.Fuzz(func(_ *testing.T, raw string) {
		_, _, _, _ = diagrams.CheckSVGText(raw, 960)
	})
}
