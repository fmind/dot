package skills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	galleryScript = "skills/diagrams-as-code/references/variants/scripts/gallery.py"
	gallerySVG    = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`
)

func runGallery(tb testing.TB, env []string, args ...string) testkit.Result {
	tb.Helper()
	return testkit.RunPythonScript(tb, galleryScript, testkit.RunOpts{Env: env}, args...)
}

func TestGalleryLabelsEscapingSortingAndSelfContainedSheet(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for _, name := range []string{"v14-blue.svg", "v3-red.svg", "v01-<b>.svg", "sketch.svg", "gallery.png", "notes.txt"} {
		writeFile(t, folder, name, gallerySVG)
	}
	res := runGallery(t, testkit.BaseEnv(t, folder), folder, "--title", "Logo & mark")
	if res.ExitCode != 0 {
		t.Fatalf("gallery failed: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(folder, "gallery.html"))
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, want := range []string{"data:image/svg+xml;base64,", "Logo &amp; mark", "v01-&lt;b&gt;.svg", "v03", "v14"} {
		if !strings.Contains(page, want) {
			t.Fatalf("gallery.html missing %q", want)
		}
	}
	if strings.Count(page, `class="light"`) != strings.Count(page, `class="dark"`) || strings.Count(page, `class="light"`) != 4 {
		t.Fatalf("unexpected light/dark card count in gallery.html")
	}
	// Numeric ordering: v01 before v03 before v14.
	i1 := strings.Index(page, "v01-&lt;b&gt;.svg")
	i3 := strings.Index(page, "v3-red.svg")
	i14 := strings.Index(page, "v14-blue.svg")
	if i1 < 0 || i3 <= i1 || i14 <= i3 {
		t.Fatalf("variants not numerically sorted: i1=%d i3=%d i14=%d", i1, i3, i14)
	}
}

func TestGalleryEmptyFolderAndPNGWithFakeChrome(t *testing.T) {
	t.Parallel()
	empty := t.TempDir()
	if r := runGallery(t, testkit.BaseEnv(t, empty), empty); r.ExitCode != 1 {
		t.Fatalf("empty folder should fail: %+v", r)
	}

	tmp := t.TempDir()
	chrome := testkit.WriteFakeChrome(t, filepath.Join(tmp, "chrome"), []byte("png"), false)
	folder := filepath.Join(tmp, "round")
	writeFile(t, folder, "v01.svg", gallerySVG)
	res := runGallery(t, testkit.BaseEnv(t, tmp, "CHROME="+chrome), folder, "--png")
	if res.ExitCode != 0 {
		t.Fatalf("gallery --png failed: %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(folder, "gallery.png"))
	if err != nil || string(got) != "png" {
		t.Fatalf("gallery.png = %q (err=%v), want png", string(got), err)
	}

	// Failed/empty screenshot preserves previous gallery.png.
	for _, tc := range []struct{ name, script string }{
		{"missing", "#!/bin/sh\nexit 0\n"},
		{"empty", "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --screenshot=*) : > \"${a#--screenshot=}\" ;; esac; done\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cDir := t.TempDir()
			badChrome := testkit.WriteExecutable(t, filepath.Join(cDir, "chrome"), tc.script, 0o700)
			f := filepath.Join(cDir, "round")
			writeFile(t, f, "v01.svg", gallerySVG)
			prev := writeFile(t, f, "gallery.png", "previous screenshot")
			if r := runGallery(t, testkit.BaseEnv(t, cDir, "CHROME="+badChrome), f, "--png"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "failed to render gallery.html") {
				t.Fatalf("expected failure for %s chrome: %+v", tc.name, r)
			}
			data, _ := os.ReadFile(prev)
			if string(data) != "previous screenshot" {
				t.Fatal("previous gallery.png overwritten")
			}
		})
	}
}

func TestGalleryRejectsOversizedFolder(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	// Exceed gallery LIMIT (15 MiB) using a real oversized SVG without monkeypatching constants.
	big := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><desc>` + strings.Repeat("a", 16*1024*1024) + `</desc></svg>`
	writeFile(t, folder, "v01.svg", big)
	res := runGallery(t, testkit.BaseEnv(t, folder), folder)
	if res.ExitCode != 1 {
		t.Fatalf("oversized folder should fail: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(folder, "gallery.html")); err == nil {
		t.Fatal("oversized gallery.html must not be written")
	}
}
