package trust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgyProjectHelpersAndPiTrustEdges(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	registry := filepath.Join(home, "projects")
	if err := os.MkdirAll(registry, 0o700); err != nil {
		t.Fatal(err)
	}

	// agyProjectFolders reads gitFolder.folderUri and rejects malformed JSON.
	projFile := filepath.Join(registry, "local-demo.json")
	got, err := agyProjectFolders(projFile, `{"projectResources":{"resources":[{"gitFolder":{"folderUri":"file://`+home+`/repo"}}]}}`)
	if err != nil {
		t.Fatalf("agyProjectFolders: %v", err)
	}
	if _, ok := got[filepath.Join(home, "repo")]; !ok {
		t.Fatalf("expected gitFolder.folderUri in %v", got)
	}
	if _, err := agyProjectFolders(projFile, "{bad"); err == nil {
		t.Fatal("expected malformed JSON error")
	}
	if _, err := agyProjectFolders(projFile, `{"projectResources":"not-an-obj"}`); err == nil {
		t.Fatal("expected non-object projectResources error")
	}

	// resolveAgyProjectSlot handles empty slug fallback and name collisions.
	idEmpty, _, ok, err := resolveAgyProjectSlot(registry, "/tmp/demo", "!!!")
	if err != nil || !ok || !strings.HasPrefix(idEmpty, "local-") || len(idEmpty) != len("local-")+24 {
		t.Fatalf("empty slug slot = (%q, %v, %v)", idEmpty, ok, err)
	}
	id1, target1, ok, err := resolveAgyProjectSlot(registry, "/tmp/one", "demo")
	if err != nil || !ok || id1 != "local-demo" {
		t.Fatalf("first slot = (%q, %v, %v)", id1, ok, err)
	}
	if err := os.WriteFile(target1, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	id2, target2, ok, err := resolveAgyProjectSlot(registry, "/tmp/one", "demo")
	if err != nil || !ok || !strings.HasPrefix(id2, "local-demo-") {
		t.Fatalf("collision slot = (%q, %v, %v)", id2, ok, err)
	}
	if err := os.WriteFile(target2, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := resolveAgyProjectSlot(registry, "/tmp/one", "demo"); err != nil || ok {
		t.Fatalf("double collision should return ok=false, got (%v, %v)", ok, err)
	}

	// Pi harnessStore rejects non-boolean entries and flips false -> true when applied.
	piStore := harnessStore{name: "pi", rel: "trust.json", mode: 0o600}
	piFile := filepath.Join(home, "trust.json")
	folder := filepath.Join(home, "app")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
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

	// agyProjectFolders empty/missing fields and invalid resource shapes.
	if got, err := agyProjectFolders(projFile, ""); err != nil || len(got) != 0 {
		t.Fatalf("empty agyProjectFolders = (%v, %v)", got, err)
	}
	if got, err := agyProjectFolders(projFile, `{}`); err != nil || len(got) != 0 {
		t.Fatalf("missing projectResources = (%v, %v)", got, err)
	}
	if _, err := agyProjectFolders(projFile, `{"projectResources":{"resources":"nope"}}`); err == nil {
		t.Fatal("expected non-array resources error")
	}
	if _, err := agyProjectFolders(projFile, `{"projectResources":{"resources":["bad"]}}`); err == nil {
		t.Fatal("expected non-object resource item error")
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
