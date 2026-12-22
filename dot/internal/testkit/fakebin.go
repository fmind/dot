package testkit

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// WriteExecutable creates parent directories and writes an executable file with the requested mode.
func WriteExecutable(tb testing.TB, path, content string, mode os.FileMode) string {
	tb.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: temp test bin dir.
		tb.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chmod(path, mode); err != nil {
		tb.Fatalf("chmod %s: %v", path, err)
	}
	return path
}

// WriteFakeChrome creates a fake Chromium script that enforces isolation flags and writes a screenshot.
func WriteFakeChrome(tb testing.TB, path string, pngBytes []byte, copySource bool) string {
	tb.Helper()
	py := RequireNativeBinary(tb, "python3")
	writeStmt := fmt.Sprintf("Path(shot).write_bytes(%s)", pythonBytesLiteral(pngBytes))
	if copySource {
		writeStmt = "Path(shot).write_text(Path(args[-1].removeprefix('file://')).read_text())"
	}
	script := fmt.Sprintf(
		"#!%s\n"+
			"import json, sys\nfrom pathlib import Path\n"+
			"args = sys.argv[1:]\n"+
			"assert '--password-store=basic' in args\n"+
			"assert '--host-resolver-rules=MAP * ^NOTFOUND' in args\n"+
			"assert '--no-proxy-server' in args\n"+
			"profile = Path(next(a.split('=', 1)[1] for a in args if a.startswith('--user-data-dir=')))\n"+
			"prefs = json.loads((profile / 'Default' / 'Preferences').read_text())\n"+
			"assert prefs['profile']['default_content_setting_values']['javascript'] == 2\n"+
			"shot = next(a.split('=', 1)[1] for a in args if a.startswith('--screenshot='))\n"+
			"%s\n",
		py,
		writeStmt,
	)
	return WriteExecutable(tb, path, script, 0o700)
}

func pythonBytesLiteral(b []byte) string {
	buf := make([]byte, 0, 2+4*len(b)+1)
	buf = append(buf, 'b', '\'')
	const hex = "0123456789abcdef"
	for _, c := range b {
		buf = append(buf, '\\', 'x', hex[c>>4], hex[c&0xf])
	}
	buf = append(buf, '\'')
	return string(buf)
}
