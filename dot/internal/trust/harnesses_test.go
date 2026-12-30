package trust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHarnessStoreEdges(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	folder := filepath.Join(home, "app")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	// Pi harnessStore rejects non-boolean entries and flips false -> true when applied.
	piStore := harnessStore{name: "pi", rel: "trust.json", mode: 0o600}
	piFile := filepath.Join(home, "trust.json")
	if err := os.WriteFile(piFile, []byte(`{"`+folder+`":"yes"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := piStore.planAdd(home, []string{folder}); err == nil {
		t.Fatal("expected non-boolean Pi trust error")
	}
	if err := os.WriteFile(piFile, []byte(`{"`+folder+`":false}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, pw, err := piStore.planAdd(home, []string{folder})
	if err != nil || len(changed) != 1 || pw == nil {
		t.Fatalf("piStore.planAdd false->true = (%v, %v, %v)", changed, pw, err)
	}
	if err := pw.apply(home); err != nil {
		t.Fatalf("apply Pi trust write: %v", err)
	}
	data, err := os.ReadFile(piFile)
	if err != nil || !strings.Contains(string(data), "true") {
		t.Fatalf("expected updated true in %q (err=%v)", data, err)
	}

	// Array harnessStore rejects non-array value.
	agyStore := harnessStore{name: "agy", rel: "bad-list.json", arrayKey: "trustedWorkspaces"}
	badList := filepath.Join(home, "bad-list.json")
	if err := os.WriteFile(badList, []byte(`{"trustedWorkspaces":"nope"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agyStore.planAdd(home, []string{folder}); err == nil {
		t.Fatal("expected non-array trustedWorkspaces error")
	}

	// readTrustText returns empty for missing file and rejects invalid UTF-8.
	if txt, err := readTrustText(filepath.Join(home, "does-not-exist.json")); err != nil || txt != "" {
		t.Fatalf("missing readTrustText = (%q, %v)", txt, err)
	}
	badUTF8 := filepath.Join(home, "bad-utf8.json")
	if err := os.WriteFile(badUTF8, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readTrustText(badUTF8); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("expected invalid UTF-8 error, got %v", err)
	}
}
