package htmlbundle

import (
	stdhtml "html"
	"strings"
	"testing"
)

func TestAuditHTMLSrcdocAndStyleDeduplication(t *testing.T) {
	t.Parallel()

	deep := `<style>body{color:#000}</style><img src="https://attacker.example/deep8.png">`
	for range 8 {
		deep = `<iframe srcdoc="` + stdhtml.EscapeString(deep) + `"></iframe>`
	}
	state := newAuditState(0, new(int))
	state.audit("<!doctype html><html><body>" + deep + "</body></html>")
	if *state.srcdocCount != 8 {
		t.Fatalf("8-deep srcdoc expanded %d times, want 8", *state.srcdocCount)
	}
	if !strings.Contains(strings.Join(state.findings, "\n"), "attacker.example") {
		t.Fatalf("expected attacker.example finding from depth 8, got %v", state.findings)
	}

	styleState := newAuditState(0, new(int))
	styleState.audit(`<!doctype html><html><head><style>body{color:#111}</style></head><body></body></html>`)
	if len(styleState.seenStyle) != 1 {
		t.Fatalf("seenStyle len = %d, want 1", len(styleState.seenStyle))
	}

	var manyIframes strings.Builder
	manyIframes.WriteString("<!doctype html><html><body>")
	for i := range 70 {
		manyIframes.WriteString(`<iframe srcdoc="<p>`)
		manyIframes.WriteRune(rune('a' + (i % 26)))
		manyIframes.WriteRune(rune('0' + (i / 26)))
		manyIframes.WriteString(`</p>"></iframe>`)
	}
	manyIframes.WriteString("</body></html>")
	capState := newAuditState(0, new(int))
	capState.audit(manyIframes.String())
	if *capState.srcdocCount != maxSrcdocExpansions {
		t.Fatalf("srcdocCount = %d, want %d", *capState.srcdocCount, maxSrcdocExpansions)
	}
	if !strings.Contains(strings.Join(capState.findings, "\n"), "exceeds max nested iframe count") {
		t.Fatalf("expected nested iframe count finding, got %v", capState.findings)
	}
}
