package privacy

import (
	"strings"
	"testing"
)

func scanText(rel, text string, tokens []string) []string {
	return scanTextWith(rel, text, compileTokens(tokens))
}

func TestScanTextEmailsSSHAndTokens(t *testing.T) {
	t.Parallel()

	badEmail := "alice@" + "corp.private"
	goodEmail := "alice@fmind.dev"
	sshKey := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + " alice@laptop"
	tokens := []string{"secretcorp"}

	if hits := scanText("ok.txt", goodEmail, tokens); len(hits) != 0 {
		t.Fatalf("unexpected hit on allowed email: %v", hits)
	}
	for _, sa := range []string{
		"websec-deployer@fmind-ai-services.iam.gserviceaccount.com",
		"websec-web@fmind-ai-services.iam",
		"worker@example.iam",
	} {
		if hits := scanText("sa.txt", sa, tokens); len(hits) != 0 {
			t.Fatalf("unexpected hit on allowed GCP service account %q: %v", sa, hits)
		}
	}
	for _, badSA := range []string{
		"sa@" + "client-prod.iam.gserviceaccount.com",
		"db@" + "client-prod.iam",
	} {
		if hits := scanText("bad_sa.txt", badSA, tokens); len(hits) == 0 {
			t.Fatalf("expected unapproved GCP service account finding for %q", badSA)
		}
	}
	hits := scanText("leak.txt", "mail\\n"+badEmail+"\n"+sshKey+"\nSecretCorp!\nsecretcorporation", tokens)
	joined := strings.Join(hits, "\n")
	if !strings.Contains(joined, "corp.private") {
		t.Fatalf("missing unapproved email finding: %v", hits)
	}
	if !strings.Contains(joined, "SSH key comment") {
		t.Fatalf("missing SSH comment finding: %v", hits)
	}
	if !strings.Contains(joined, "SecretCorp") {
		t.Fatalf("missing token finding: %v", hits)
	}
	if strings.Contains(joined, "secretcorporation") {
		t.Fatalf("token boundary check failed: %v", hits)
	}
	if envHits := scanText("env.txt", "MY_SECRETCORP_TOKEN=1", tokens); !strings.Contains(strings.Join(envHits, "\n"), "SECRETCORP") {
		t.Fatalf("underscore-delimited token should still trigger: %v", envHits)
	}

	trailingEmail := "bob@" + "secret.corp"
	trailing := scanText("dot.txt", "contact: "+trailingEmail+".", tokens)
	trailingJoined := strings.Join(trailing, "\n")
	if !strings.Contains(trailingJoined, trailingEmail) || strings.Contains(trailingJoined, trailingEmail+".") {
		t.Fatalf("trailing-dot email backtrack failed: %v", trailing)
	}

	// Case-expanding Unicode characters (İ U+0130, K U+212A) must not panic or slice tokens incorrectly.
	unicodeHits := scanText("uni.txt", "İİİ prefix K secretcorp suffix İ", tokens)
	if !strings.Contains(strings.Join(unicodeHits, "\n"), "secretcorp") {
		t.Fatalf("unicode case-fold token detection failed: %v", unicodeHits)
	}

	// Overlapping tokens must not let a boundary-rejected longer token shadow a valid shorter token,
	// while an accepted longer token must not emit a duplicate finding for a contained shorter token.
	overlap1 := strings.Join(scanText("ov1.txt", "acme.corporate", []string{"acme.corp", "acme"}), "\n")
	if !strings.Contains(overlap1, `"acme"`) {
		t.Fatalf("expected shorter token acme to match in acme.corporate, got: %s", overlap1)
	}
	overlap2 := strings.Join(scanText("ov2.txt", "xclient-acme", []string{"client-acme", "acme"}), "\n")
	if !strings.Contains(overlap2, `"acme"`) {
		t.Fatalf("expected shorter token acme to match in xclient-acme, got: %s", overlap2)
	}
	dedupeHits := scanText("dedupe.txt", "deploy acme-corp now", []string{"acme-corp", "acme"})
	if len(dedupeHits) != 1 || !strings.Contains(dedupeHits[0], `"acme-corp"`) {
		t.Fatalf("expected single finding for acme-corp without duplicate acme, got: %v", dedupeHits)
	}
	nonUTF8Hits := scanBlobString("latin1.txt", "latin1\xe9 secretcorp\n", compileTokens([]string{"secretcorp"}))
	if len(nonUTF8Hits) != 1 || !strings.Contains(nonUTF8Hits[0], "secretcorp") {
		t.Fatalf("non-UTF-8 text must still be scanned, got: %v", nonUTF8Hits)
	}

	// Escaped whitespace immediately before @ must not produce bogus empty-local email hits.
	for _, sample := range []string{`foo\n@corp.example`, `bar\t@secret.corp`, `baz\r@corp.private`} {
		if got := scanText("esc.txt", sample, nil); len(got) != 0 {
			t.Fatalf("unexpected empty-local email finding for %q: %v", sample, got)
		}
	}

	// Escaped spaces (\x20, \u0020) and literal backslash (\\) must not hide private emails.
	privateEmail := "alice@" + "corp.internal"
	for _, sample := range []string{`\x20` + privateEmail, `\u0020` + privateEmail, `\\` + privateEmail} {
		if got := scanText("esc_email.txt", sample, nil); !strings.Contains(strings.Join(got, "\n"), privateEmail) {
			t.Fatalf("expected private email hit for %q, got %v", sample, got)
		}
	}
}

func FuzzScanText(f *testing.F) {
	f.Add("hello@example.com")
	f.Add("foo@" + "bar.corp ssh-ed25519 AAAA " + "user" + "@host")
	f.Fuzz(func(_ *testing.T, input string) {
		_ = scanText("fuzz.txt", input, []string{"acmehost"})
	})
}

func BenchmarkScanText(b *testing.B) {
	matcher := compileTokens([]string{"secretcorp", "workhost", "internal-client", "my-laptop", "acme-prod"})
	sample := strings.Repeat("func process(ctx context.Context) error { return nil }\ncontact: dev@fmind.dev\n", 120) +
		"contact: dev@fmind.dev ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI dev@fmind.dev\n"
	for b.Loop() {
		_ = scanTextWith("bench.go", sample, matcher)
	}
}
