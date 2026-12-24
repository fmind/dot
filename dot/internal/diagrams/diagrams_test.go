package diagrams_test

import (
	"bytes"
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
