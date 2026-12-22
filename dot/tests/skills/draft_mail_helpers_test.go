package skills_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fmind/dot/dot/internal/testkit"
)

const (
	draftEmailScript = "skills/write/references/mail/scripts/draft_email.py"
	sampleSigHTML    = `<div dir="ltr"><b>Médéric HURIER (Fmind)</b><br>AI Architect - Fmind</div>`
)

func b64url(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

type fakeMailCall struct {
	Args    []string `json:"args"`
	Cwd     string   `json:"cwd"`
	RawMIME string   `json:"raw_mime"`
}

func runDraftEmail(tb testing.TB, scenario map[string]any, args ...string) (testkit.Result, []fakeMailCall) {
	tb.Helper()
	tmp := tb.TempDir()
	py := testkit.RequireNativeBinary(tb, "python3")
	logPath := filepath.Join(tmp, "mail.jsonl")
	scenPath := writeFile(tb, tmp, "scenario.json", mustJSON(tb, scenario))
	fakeGWS := fmt.Sprintf(`#!%s
import base64, json, sys
from pathlib import Path
args = sys.argv[1:]
cwd = Path.cwd()
raw_mime = ""
if "--upload" in args:
    up = cwd / args[args.index("--upload") + 1]
    if up.is_file():
        raw_mime = base64.b64encode(up.read_bytes()).decode("ascii")
with Path(%q).open("a") as f:
    f.write(json.dumps({"args": args, "cwd": str(cwd), "raw_mime": raw_mime}) + "\n")
scen = json.loads(Path(%q).read_text())
if "sendAs" in args and "list" in args:
    print(json.dumps({"sendAs": [{"sendAsEmail": "github@fmind.dev", "isDefault": True}]}))
elif "sendAs" in args and "get" in args:
    print(json.dumps(scen.get("sendAs", {
        "sendAsEmail": "github@fmind.dev",
        "displayName": "Médéric HURIER (Fmind)",
        "isDefault": True,
        "signature": %q,
    })))
elif "messages" in args and "get" in args:
    print(json.dumps(scen["parent"]))
elif "drafts" in args and ("create" in args or "update" in args):
    if scen.get("fail_create"):
        sys.stderr.write("HTTP request failed: reset\n")
        sys.exit(1)
    print(json.dumps(scen.get("draft", {"id": "r-draft-202"})))
elif "drafts" in args and "get" in args:
    if scen.get("readback_error"):
        sys.stderr.write(scen["readback_error"] + "\n")
        sys.exit(1)
    print(json.dumps(scen.get("readback", {"id": "r-draft-202", "message": {"id": "msg-202", "threadId": "thread_abc_123"}})))
else:
    sys.stderr.write(f"unexpected gws args: {args}\n")
    sys.exit(2)
`, py, logPath, scenPath, sampleSigHTML)
	testkit.WriteExecutable(tb, filepath.Join(tmp, "gws"), fakeGWS, 0o755)
	env := testkit.BaseEnv(tb, tmp, "PATH="+tmp+string(os.PathListSeparator)+filepath.Dir(py)+string(os.PathListSeparator)+"/usr/bin:/bin")
	res := testkit.RunPythonScript(tb, draftEmailScript, testkit.RunOpts{Env: env}, args...)
	var calls []fakeMailCall
	if data, err := os.ReadFile(logPath); err == nil {
		for _, line := range splitLines(string(data)) {
			if line == "" {
				continue
			}
			var c fakeMailCall
			if err := json.Unmarshal([]byte(line), &c); err != nil {
				tb.Fatal(err)
			}
			calls = append(calls, c)
		}
	}
	return res, calls
}

type parsedPart struct {
	contentType string
	filename    string
	body        string
}

func parseUploadedMIME(tb testing.TB, rawB64 string) (*mail.Message, []parsedPart) {
	tb.Helper()
	rawBytes, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		tb.Fatalf("decode base64 MIME: %v", err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(rawBytes))
	if err != nil {
		tb.Fatalf("parse RFC5322 message: %v\nraw:\n%s", err, string(rawBytes))
	}
	var parts []parsedPart
	var walk func(ct string, r io.Reader)
	walk = func(ct string, r io.Reader) {
		mediaType, params, err := mime.ParseMediaType(ct)
		if err != nil {
			tb.Fatalf("parse Content-Type %q: %v", ct, err)
		}
		if strings.HasPrefix(mediaType, "multipart/") {
			mr := multipart.NewReader(r, params["boundary"])
			for {
				p, err := mr.NextPart()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					tb.Fatalf("read multipart part: %v", err)
				}
				subCT := p.Header.Get("Content-Type")
				if strings.HasPrefix(subCT, "multipart/") {
					walk(subCT, p)
					continue
				}
				data, err := io.ReadAll(p)
				if err != nil {
					tb.Fatal(err)
				}
				mt, _, _ := mime.ParseMediaType(subCT)
				parts = append(parts, parsedPart{
					contentType: mt,
					filename:    p.FileName(),
					body:        string(data),
				})
			}
		}
	}
	walk(msg.Header.Get("Content-Type"), msg.Body)
	return msg, parts
}

func mailCallContext(args []string) string {
	for i := range len(args) - 1 {
		if args[i] == "sendAs" {
			return "sendAs." + args[i+1]
		}
		if args[i] == "messages" {
			return "messages." + args[i+1]
		}
		if args[i] == "drafts" {
			return "drafts." + args[i+1]
		}
	}
	return strings.Join(args, " ")
}

func lastUploadedMIME(tb testing.TB, calls []fakeMailCall) (*mail.Message, []parsedPart) {
	tb.Helper()
	for _, c := range slices.Backward(calls) {
		if c.RawMIME != "" {
			return parseUploadedMIME(tb, c.RawMIME)
		}
	}
	tb.Fatalf("no uploaded MIME payload found in %d calls", len(calls))
	return nil, nil
}
