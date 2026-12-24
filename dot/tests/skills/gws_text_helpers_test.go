package skills_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/testkit"
)

func assertJSONRuntimeError(t *testing.T, res testkit.Result, wantMsg string) {
	t.Helper()
	if res.ExitCode != 1 || res.Stdout != "" {
		t.Fatalf("expected exit 1 and empty stdout, got %+v", res)
	}
	var env report.ErrorEnvelope
	if err := json.Unmarshal([]byte(res.Stderr), &env); err != nil {
		t.Fatalf("stderr is not valid JSON error envelope: %v (%q)", err, res.Stderr)
	}
	if env.ErrorCode != "runtime_error" || env.Message != wantMsg {
		t.Fatalf("error envelope = %+v, want (runtime_error, %q)", env, wantMsg)
	}
}

func runGWSHelper(tb testing.TB, name, content string, stdin bool, args ...string) testkit.Result {
	tb.Helper()
	tmp := tb.TempDir()
	src := writeFile(tb, tmp, "content.txt", content)
	fullArgs := make([]string, 0, len(args)+1)
	if stdin {
		fullArgs = append(fullArgs, "-")
	} else {
		fullArgs = append(fullArgs, src)
	}
	fullArgs = append(fullArgs, args...)
	opts := testkit.RunOpts{
		Dir: tmp,
		Env: testkit.BaseEnv(tb, tmp, "PATH="+tmp),
	}
	if stdin {
		opts.Stdin = content
	}
	sub := strings.ReplaceAll(name, "_", "-")
	cmdArgs := append([]string{"tool", "gws", sub}, fullArgs...)
	return testkit.Run(tb, opts, testkit.DotBinary(tb), cmdArgs...)
}

func TestChatPreservesUnicodeNewlinesShellTextAndCode(t *testing.T) {
	t.Parallel()
	text := "*Update*\n- Médéric 😀\n`$(touch SHOULD_NOT_EXIST)` and `**kwargs`\n```\n# literal **code**\n```\n"
	res := runGWSHelper(t, "chat_body", text, true, "--thread", "spaces/example/threads/topic")
	if res.ExitCode != 0 || res.Stderr != "" {
		t.Fatalf("chat_body failed: %+v", res)
	}
	var got struct {
		Text         string `json:"text"`
		MarkupSyntax string `json:"markupSyntax"`
		Thread       struct {
			Name string `json:"name"`
		} `json:"thread"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != text || got.MarkupSyntax != "MARKUP_SYNTAX_CHAT" || got.Thread.Name != "spaces/example/threads/topic" {
		t.Fatalf("unexpected chat body: %+v", got)
	}
}

func TestChatMarkdownIsExplicitAndPreservesBody(t *testing.T) {
	t.Parallel()
	text := "# Title\n\n## Section\n\n### Details\n\n**Ready** [Read](https://example.com)\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n"
	res := runGWSHelper(t, "chat_body", text, false, "--syntax", "markdown")
	if res.ExitCode != 0 {
		t.Fatalf("chat_body markdown failed: %+v", res)
	}
	var got struct {
		Text         string `json:"text"`
		MarkupSyntax string `json:"markupSyntax"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got.Text != text || got.MarkupSyntax != "MARKUP_SYNTAX_MARKDOWN" {
		t.Fatalf("unexpected markdown chat body: %+v", got)
	}
}

func TestChatRejectsBrokenRequests(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, text, diag string
		args             []string
		wantExit         int
	}{
		{"empty", " \n", "empty", nil, 1},
		{"heading", "# Heading\n", "bold label", nil, 1},
		{"deep-heading", "#### Deep heading\n", "3 heading levels", []string{"--syntax", "markdown"}, 1},
		{"table", "| A | B |\n| --- | --- |\n", "table", nil, 1},
		{"bold", "**bold**", "--syntax markdown", nil, 1},
		{"link", "[link](https://example.com)", "--syntax markdown", nil, 1},
		{"lang-fence", "```python\npass\n```", "language label", nil, 1},
		{"trailing-fence", "```\npass\n```extra", "fence", nil, 1},
		{"tilde-fence", "~~~python\npass\n~~~", "fence", nil, 1},
		{"unclosed-fence", "```\nmissing end", "close", nil, 1},
		{"oversized", strings.Repeat("😀", 7501), "30000-byte", nil, 1},
		{"empty-thread", "Ready", "thread", []string{"--thread", ""}, 2},
		{"wrong-thread", "Ready", "thread", []string{"--thread", "spaces/example/messages/wrong"}, 2},
		{"query-thread", "Ready", "thread", []string{"--thread", "spaces/a/threads/b?x=1"}, 2},
		{"dot-thread", "Hello", "thread", []string{"--thread", "spaces/a/threads/."}, 2},
		{"dotdot-thread", "Hello", "thread", []string{"--thread", "spaces/a/threads/.."}, 2},
		{"oversized-bytes", strings.Repeat("x", 35000), "30000-byte", nil, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			res := runGWSHelper(t, "chat_body", tc.text, false, tc.args...)
			if res.ExitCode != tc.wantExit || res.Stdout != "" || !strings.Contains(res.Stderr, tc.diag) {
				t.Fatalf("expected exit %d with %q, got %+v", tc.wantExit, tc.diag, res)
			}
		})
	}
}

func TestPagesCombineRejectPartialAndHandleErrors(t *testing.T) {
	t.Parallel()
	pages := []any{
		map[string]any{"files": []any{map[string]any{"name": "a\u2028b"}}, "nextPageToken": "next"},
		map[string]any{"files": []any{map[string]any{"name": "second"}}},
	}
	combined := mustJSON(t, pages[0]) + "\n" + mustJSON(t, pages[1])
	res := runGWSHelper(t, "pages", combined, false, "--items", "files")
	if res.ExitCode != 0 {
		t.Fatalf("pages failed: %+v", res)
	}
	var out struct {
		Items     []map[string]string `json:"items"`
		Complete  bool                `json:"complete"`
		PageCount int                 `json:"pageCount"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Complete || out.PageCount != 2 || len(out.Items) != 2 || out.Items[0]["name"] != "a\u2028b" || out.Items[1]["name"] != "second" {
		t.Fatalf("unexpected pages output: %+v", out)
	}

	for _, bad := range []string{"", "not json", "[]", `{"error":{"message":"PRIVATE"}}`, `{"files":{}}`, `{"nextPageToken":5}`, "{}\n{}"} {
		r := runGWSHelper(t, "pages", bad, false, "--items", "files")
		if r.ExitCode != 1 || r.Stdout != "" || strings.Contains(r.Stderr, "PRIVATE") {
			t.Fatalf("bad stream %q failed wrong: %+v", bad, r)
		}
	}

	for _, partial := range []map[string]any{
		{"files": []any{map[string]any{"id": "one"}}, "nextPageToken": "next"},
		{"files": []any{map[string]any{"id": "one"}}, "incompleteSearch": true},
	} {
		txt := mustJSON(t, partial)
		if r := runGWSHelper(t, "pages", txt, false, "--items", "files"); r.ExitCode != 1 || !strings.Contains(r.Stderr, "incomplete") {
			t.Fatalf("partial must fail without flag: %+v", r)
		}
		okRes := runGWSHelper(t, "pages", txt, false, "--items", "files", "--allow-incomplete")
		if okRes.ExitCode != 0 || !strings.Contains(okRes.Stdout, `"complete": false`) && !strings.Contains(okRes.Stdout, `"complete":false`) {
			t.Fatalf("partial allow-incomplete failed: %+v", okRes)
		}
	}

	nullRes := runGWSHelper(t, "pages", `{"files": [{"id": "1"}], "nextPageToken": null, "incompleteSearch": null}`, false, "--items", "files")
	if nullRes.ExitCode != 0 || !strings.Contains(nullRes.Stdout, `"complete": true`) && !strings.Contains(nullRes.Stdout, `"complete":true`) {
		t.Fatalf("null fields failed: %+v", nullRes)
	}

	blankItem := runGWSHelper(t, "pages", `{"files": [{"id": "1"}]}`, false, "--items", "   ")
	if blankItem.ExitCode != 2 || !strings.Contains(strings.ToLower(blankItem.Stderr), "items") {
		t.Fatalf("blank --items failed: %+v", blankItem)
	}

	badUTF8 := writeFile(t, t.TempDir(), "pages.json", "{\"files\":[{\"name\":\"PRIVATE \xe9\"}]}")
	uRes := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, testkit.DotBinary(t), "tool", "gws", "pages", badUTF8, "--items", "files")
	assertJSONRuntimeError(t, uRes, "input is not valid UTF-8; retain only UTF-8 gws stdout")
}

func docsPara(text string) map[string]any {
	return map[string]any{"paragraph": map[string]any{"elements": []any{map[string]any{"textRun": map[string]any{"content": text}}}}}
}

func TestDocsTextExtractionChipsDropdownsSuggestionsAndErrors(t *testing.T) {
	t.Parallel()
	child := map[string]any{
		"tabProperties": map[string]any{"tabId": "child", "title": "Child"},
		"documentTab":   map[string]any{"body": map[string]any{"content": []any{docsPara("child\n")}}},
	}
	table := map[string]any{
		"table": map[string]any{"tableRows": []any{map[string]any{"tableCells": []any{
			map[string]any{"content": []any{docsPara("one\n")}},
			map[string]any{"content": []any{docsPara("two\n")}},
		}}}},
	}
	doc := map[string]any{
		"documentId": "doc",
		"body":       map[string]any{"content": []any{docsPara("legacy duplicate")}},
		"tabs": []any{map[string]any{
			"tabProperties": map[string]any{"tabId": "parent", "title": "Parent"},
			"documentTab": map[string]any{
				"body":      map[string]any{"content": []any{docsPara("intro 😀\n"), table}},
				"headers":   map[string]any{"h": map[string]any{"content": []any{docsPara("heading\n")}}},
				"footers":   map[string]any{"f": map[string]any{"content": []any{docsPara("footer\n")}}},
				"footnotes": map[string]any{"n": map[string]any{"content": []any{docsPara("note\n")}}},
			},
			"childTabs": []any{child},
		}},
	}
	res := runGWSHelper(t, "docs_text", mustJSON(t, doc), false)
	if res.ExitCode != 0 || strings.Contains(res.Stdout, "legacy duplicate") {
		t.Fatalf("docs_text tabs failed: %+v", res)
	}
	var parsed struct {
		Coverage            string `json:"coverage"`
		SuggestionsViewMode string `json:"suggestionsViewMode"`
		Sections            []struct {
			TabID string `json:"tabId"`
			Text  string `json:"text"`
		} `json:"sections"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &parsed); err != nil {
		t.Fatal(err)
	}
	wantTexts := []string{"intro 😀\none\ttwo\n", "heading\n", "footer\n", "note\n", "child\n"}
	if len(parsed.Sections) != len(wantTexts) || parsed.Sections[len(parsed.Sections)-1].TabID != "child" {
		t.Fatalf("unexpected sections: %+v", parsed.Sections)
	}
	for i, w := range wantTexts {
		if parsed.Sections[i].Text != w {
			t.Fatalf("section %d = %q, want %q", i, parsed.Sections[i].Text, w)
		}
	}

	legacy := runGWSHelper(t, "docs_text", mustJSON(t, map[string]any{"body": map[string]any{"content": []any{docsPara("first")}}}), false)
	if legacy.ExitCode != 0 || !strings.Contains(legacy.Stdout, "first tab") {
		t.Fatalf("legacy docs_text failed: %+v", legacy)
	}

	chips := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
		map[string]any{"textRun": map[string]any{"content": "Owner "}},
		map[string]any{"person": map[string]any{"personProperties": map[string]any{"name": "Ada Lovelace", "email": "ada@example.com"}}},
		map[string]any{"person": map[string]any{"personProperties": map[string]any{"email": "grace@example.com"}}},
		map[string]any{"richLink": map[string]any{"richLinkProperties": map[string]any{"title": "Q3 plan", "uri": "https://example.com/q3"}}},
		map[string]any{"dateElement": map[string]any{"dateElementProperties": map[string]any{"displayText": "Oct 2, 2026"}}},
		map[string]any{"dateElement": map[string]any{}},
		map[string]any{"textRun": map[string]any{"content": "\n"}},
	}}}}}}
	chipRes := runGWSHelper(t, "docs_text", mustJSON(t, chips), false)
	if chipRes.ExitCode != 0 || !strings.Contains(chipRes.Stdout, "Owner [person: Ada Lovelace][person: grace@example.com][link: Q3 plan][date: Oct 2, 2026][date]\\n") {
		t.Fatalf("chips failed: %+v", chipRes)
	}

	for _, tc := range []struct {
		props map[string]any
		want  string
	}{
		{map[string]any{"displayValue": "Blocked"}, "Status: [dropdown: Blocked]\\n"},
		{map[string]any{"displayValue": "En cours"}, "Status: [dropdown: En cours]\\n"}, // typos: ignore-line
		{map[string]any{}, "Status: [dropdown]\\n"},
		{map[string]any{"displayValue": ""}, "Status: [dropdown]\\n"},
	} {
		dd := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
			map[string]any{"textRun": map[string]any{"content": "Status: "}},
			map[string]any{"dropdown": map[string]any{"dropdownProperties": tc.props}},
			map[string]any{"textRun": map[string]any{"content": "\n"}},
		}}}}}}
		r := runGWSHelper(t, "docs_text", mustJSON(t, dd), false)
		if r.ExitCode != 0 || !strings.Contains(r.Stdout, tc.want) {
			t.Fatalf("dropdown %v failed: %+v", tc.props, r)
		}
	}

	nullTR := map[string]any{"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
		map[string]any{"textRun": nil},
		map[string]any{"textRun": map[string]any{}},
		map[string]any{"textRun": map[string]any{"content": "safe"}},
		map[string]any{"footnoteReference": map[string]any{"footnoteId": "fn1", "footnoteNumber": "1"}},
		map[string]any{"textRun": map[string]any{"content": "\n"}},
	}}}}}}
	if r := runGWSHelper(t, "docs_text", mustJSON(t, nullTR), false); r.ExitCode != 0 || !strings.Contains(r.Stdout, "safe[footnote: 1]\\n") {
		t.Fatalf("null textRun failed: %+v", r)
	}

	sugg := map[string]any{
		"documentId":          "doc1",
		"title":               "Proposal",
		"suggestionsViewMode": "SUGGESTIONS_INLINE",
		"body": map[string]any{"content": []any{map[string]any{"paragraph": map[string]any{"elements": []any{
			map[string]any{"textRun": map[string]any{"content": "Price: "}},
			map[string]any{"textRun": map[string]any{"content": "$100", "suggestedDeletionIds": []string{"s1"}}},
			map[string]any{"textRun": map[string]any{"content": "$200", "suggestedInsertionIds": []string{"s1"}}},
			map[string]any{"textRun": map[string]any{"content": "\n"}},
		}}}}},
	}
	if r := runGWSHelper(t, "docs_text", mustJSON(t, sugg), false); r.ExitCode != 0 || !strings.Contains(r.Stdout, "Price: [del: $100][ins: $200]\\n") {
		t.Fatalf("suggestions failed: %+v", r)
	}

	for _, tc := range []struct{ text, recovery string }{
		{"[]", "expected a successful documents.get object"},
		{`{"error":{"message":"PRIVATE"}}`, "expected a successful documents.get object"},
		{`{"title":"PRIVATE"}`, "no body or tabs; fetch documents.get with includeTabsContent=true"},
		{`{"tabs":[{"tabProperties":{"tabId":"t1","title":"PRIVATE"},"documentTab":{}}]}`, "body missing; fetch document content without a metadata-only field mask"},
		{`{"title":"PRIVATE"`, "invalid JSON near character 18"},
		{`{"tabs":[{"title":"PRIVATE"}]}`, "invalid or unreadable Docs input (KeyError); fetch full tab content"},
	} {
		r := runGWSHelper(t, "docs_text", tc.text, false)
		if strings.Contains(r.Stderr, "PRIVATE") {
			t.Fatalf("recovery %q leaked PRIVATE: %+v", tc.text, r)
		}
		assertJSONRuntimeError(t, r, tc.recovery)
	}

	badPath := filepath.Join(t.TempDir(), "document.json")
	if err := os.WriteFile(badPath, []byte("{\"title\":\"PRIVATE \xe9\"}"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertJSONRuntimeError(t, testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, testkit.DotBinary(t), "tool", "gws", "docs-text", badPath), "invalid or unreadable Docs input (UnicodeDecodeError); fetch full tab content")

	miss := testkit.Run(t, testkit.RunOpts{Env: testkit.BaseEnv(t, t.TempDir())}, testkit.DotBinary(t), "tool", "gws", "docs-text", filepath.Join(t.TempDir(), "nonexistent.json"))
	lowErr := strings.ToLower(miss.Stderr)
	if miss.ExitCode != 1 || strings.Contains(miss.Stderr, "fetch full tab content") || (!strings.Contains(lowErr, "nonexistent") && !strings.Contains(lowErr, "not found") && !strings.Contains(lowErr, "read")) {
		t.Fatalf("missing docs file failed: %+v", miss)
	}
}
