package secret

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxSecretBytes = 65536
	secretsRel     = ".config/dot/secrets" //nolint:gosec // G101: directory path, not a credential
)

var nameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// Deps supplies injectable IO, exec, and prompt boundaries for unit testing.
type Deps struct {
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	Home     string
	NoColor  bool
	ExecFn   func(argv0 string, argv, envv []string) error
	PromptFn func(prompt string) (string, error)
}

// Entry describes one secret checked or listed by `with-secret`.
type Entry struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Source string `json:"source,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Error  string `json:"error,omitempty"`
}

func defaultDeps(d *Deps) {
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.Stdout == nil {
		d.Stdout = os.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = os.Stderr
	}
	if d.ExecFn == nil {
		d.ExecFn = syscall.Exec
	}
	if d.PromptFn == nil {
		d.PromptFn = func(prompt string) (string, error) {
			fd := int(os.Stdin.Fd())
			if f, ok := d.Stdin.(*os.File); ok {
				fd = int(f.Fd())
			}
			_, _ = io.WriteString(d.Stderr, prompt)
			b, err := term.ReadPassword(fd)
			_, _ = io.WriteString(d.Stderr, "\n")
			return string(b), err
		}
	}
}

func resolveHome(d *Deps) error {
	h, err := fsx.ResolveHome(d.Home)
	if err != nil {
		return err
	}
	d.Home = h
	return nil
}

// ValidateName enforces uppercase env-var syntax and rejects retired UV_PUBLISH_TOKEN.
func ValidateName(name string) error {
	if !nameRe.MatchString(name) {
		return errs.NewUsage("NAME: expected an uppercase environment variable name")
	}
	// PyPI packages publish through Trusted Publishing in CI, not a personal token.
	if name == "UV_PUBLISH_TOKEN" {
		return errs.NewUsage("NAME: PyPI publishing uses Trusted Publishing, not a personal token")
	}
	return nil
}

func decodeSecret(name string, raw []byte) (string, error) {
	if len(raw) > maxSecretBytes {
		return "", errs.New(errs.CodePermission, name+": personal secret exceeds 64 KiB")
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "", errs.New(errs.CodePermission, name+": personal secret contains a NUL byte")
	}
	if !utf8.Valid(raw) {
		return "", errs.New(errs.CodePermission, name+": personal secret is not valid UTF-8")
	}
	val := strings.TrimRight(string(raw), "\r\n")
	if val == "" || strings.ContainsAny(val, "\r\n") {
		return "", errs.New(errs.CodePermission, name+": personal secret is empty or contains a line break")
	}
	return val, nil
}

func openSecretsDir(home, name string, create bool) (int, error) {
	secretsDir := filepath.Join(home, secretsRel)
	if err := fsx.RejectSymlinkPath(secretsDir, home, "secret directory"); err != nil {
		return -1, errs.New(errs.CodePermission, name+": personal secret directory must be an owner-only directory (chmod 700)")
	}
	if create {
		if err := os.MkdirAll(secretsDir, 0o700); err != nil {
			return -1, errs.New(errs.CodePermission, name+": personal secret directory must be an owner-only directory (chmod 700)")
		}
	}
	fd, st, err := fsx.OpenOwnedDir(secretsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return -1, errs.New(errs.CodePermission, name+": cannot read personal secret; configure ~/.config/dot/secrets/"+name)
		}
		return -1, errs.New(errs.CodePermission, name+": personal secret directory must be an owner-only directory (chmod 700)")
	}
	if uint64(st.Mode&0o7777)&^0o700 != 0 {
		_ = unix.Close(fd)
		return -1, errs.New(errs.CodePermission, name+": personal secret directory must be an owner-only directory (chmod 700)")
	}
	return fd, nil
}

func readSecretFile(home, name string) (string, error) {
	dirFD, err := openSecretsDir(home, name, false)
	if err != nil {
		return "", err
	}
	defer func() { _ = unix.Close(dirFD) }()

	fd, err := unix.Openat(dirFD, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errs.New(errs.CodePermission, name+": cannot read personal secret; configure ~/.config/dot/secrets/"+name)
		}
		return "", errs.New(errs.CodePermission, name+": personal secret must be an owner-only regular file (chmod 600)")
	}
	defer func() { _ = unix.Close(fd) }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "", errs.New(errs.CodePermission, name+": personal secret must be an owner-only regular file (chmod 600)")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || !fsx.IsCurrentUID(st.Uid) || uint64(st.Mode&0o7777)&^0o600 != 0 {
		return "", errs.New(errs.CodePermission, name+": personal secret must be an owner-only regular file (chmod 600)")
	}
	var buf bytes.Buffer
	chunk := make([]byte, 4096)
	remaining := maxSecretBytes + 1
	for remaining > 0 {
		readLen := min(len(chunk), remaining)
		n, rerr := unix.Read(fd, chunk[:readLen])
		if n > 0 {
			buf.Write(chunk[:n])
			remaining -= n
		}
		if rerr != nil {
			if errors.Is(rerr, syscall.EINTR) {
				continue
			}
			return "", errs.New(errs.CodePermission, name+": cannot read personal secret")
		}
		if n == 0 {
			break
		}
	}
	return decodeSecret(name, buf.Bytes())
}

func resolveSecret(home, name string) (val, source string, err error) {
	if val, ok := os.LookupEnv(name); ok {
		if val == "" || strings.ContainsAny(val, "\r\n") {
			return "", "", errs.New(errs.CodePermission, name+": credential is empty or contains a line break; no personal fallback was used")
		}
		return val, "env", nil
	}
	val, err = readSecretFile(home, name)
	if err != nil {
		return "", "", err
	}
	return val, "file", nil
}

// Check validates presence and permissions for names without ever printing values.
func Check(names []string, asJSON bool, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if len(names) == 0 {
		return errs.NewUsage("usage: with-secret --check [-j|--json] NAME [NAME...]")
	}
	for _, n := range names {
		if err := ValidateName(n); err != nil {
			return err
		}
	}
	entries := make([]Entry, 0, len(names))
	passed := true
	for _, n := range names {
		_, src, err := resolveSecret(d.Home, n)
		if err != nil {
			passed = false
			if !asJSON {
				return err
			}
			entries = append(entries, Entry{Name: n, Status: "error", Error: err.Error()})
			continue
		}
		entries = append(entries, Entry{Name: n, Status: "ok", Source: src})
	}
	if asJSON {
		if err := report.WriteJSON(d.Stdout, struct {
			Mode    string  `json:"mode"`
			Passed  bool    `json:"passed"`
			Secrets []Entry `json:"secrets"`
		}{Mode: "check", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	color := report.UseColor(d.Stdout, d.NoColor)
	for _, e := range entries {
		line := report.Style(e.Name, "bold", color) + ": " + report.Style("ok", "pass", color) + " (" + e.Source + ")\n"
		if _, err := io.WriteString(d.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

// List inspects stored secret file names and permissions without opening secret contents.
func List(asJSON bool, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	secretsDir := filepath.Join(d.Home, secretsRel)
	if err := fsx.RejectSymlinkPath(secretsDir, d.Home, "secret directory"); err != nil {
		return err
	}
	dirFD, dirSt, err := fsx.OpenOwnedDir(secretsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emitList(d, []Entry{}, true, asJSON)
		}
		return errs.New(errs.CodePermission, "personal secret directory must be an owner-only directory (chmod 700)")
	}
	defer func() { _ = unix.Close(dirFD) }()
	if uint64(dirSt.Mode&0o7777)&^0o700 != 0 {
		return errs.New(errs.CodePermission, "personal secret directory must be an owner-only directory (chmod 700)")
	}
	names, rerr := fsx.ReadDirNamesFD(dirFD, secretsDir)
	if rerr != nil {
		return errs.New(errs.CodePermission, "unable to list personal secret directory")
	}
	slices.Sort(names)
	entries := make([]Entry, 0, len(names))
	passed := true
	for _, name := range names {
		var st unix.Stat_t
		if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "invalid", Error: "unable to inspect entry"})
			continue
		}
		mode := uint64(st.Mode & 0o7777)
		modeStr := fmt.Sprintf("%04o", mode)
		if st.Mode&unix.S_IFMT != unix.S_IFREG {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "invalid", Mode: modeStr, Error: "not a regular file"})
			continue
		}
		if !fsx.IsCurrentUID(st.Uid) {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "insecure", Mode: modeStr, Error: "not owned by current user"})
			continue
		}
		if mode != 0o600 && mode != 0o400 {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "insecure", Mode: modeStr, Error: "expected 0600 or 0400"})
			continue
		}
		entries = append(entries, Entry{Name: name, Status: "ok", Mode: modeStr})
	}
	return emitList(d, entries, passed, asJSON)
}

func emitList(d Deps, entries []Entry, passed, asJSON bool) error {
	if asJSON {
		if err := report.WriteJSON(d.Stdout, struct {
			Mode    string  `json:"mode"`
			Passed  bool    `json:"passed"`
			Secrets []Entry `json:"secrets"`
		}{Mode: "list", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
	} else if len(entries) == 0 {
		_, err := io.WriteString(d.Stdout, "No secrets stored in ~/.config/dot/secrets.\n")
		return err
	} else {
		rows := make([][]string, len(entries))
		for i, e := range entries {
			rows[i] = []string{e.Name, strings.ToUpper(e.Status), e.Mode, e.Error}
		}
		if err := report.WriteTable(d.Stdout, []string{"NAME", "STATUS", "MODE", "DETAIL"}, rows, report.TableOptions{
			NoColor: d.NoColor,
			CellStyle: func(_, c int, cell string) string {
				switch c {
				case 0:
					return "bold"
				case 1:
					if cell == "OK" {
						return "pass"
					}
					return "fail"
				default:
					return "dim"
				}
			},
		}); err != nil {
			return err
		}
	}
	if !passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

// Set stores one validated secret in ~/.config/dot/secrets/NAME (0600) via hidden TTY input.
func Set(ctx context.Context, name string, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if err := ValidateName(name); err != nil {
		return err
	}
	if !report.IsReaderTTY(d.Stdin) || !report.IsTTY(d.Stderr) {
		return errs.New(errs.CodePermission, name+": interactive terminal required; run 'with-secret --set "+name+"' in your terminal")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dirFD, err := openSecretsDir(d.Home, name, true)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dirFD) }()

	var st unix.Stat_t
	exists := true
	if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return errs.New(errs.CodePermission, name+": unable to inspect secret file")
		}
		exists = false
	}
	if exists {
		if st.Mode&unix.S_IFMT != unix.S_IFREG {
			return errs.New(errs.CodePermission, name+": secret file must be a regular file")
		}
		if !fsx.IsCurrentUID(st.Uid) {
			return errs.New(errs.CodePermission, name+": personal secret must be owned by current user")
		}
	}
	note := "new file; empty cancels"
	if exists {
		note = "replaces existing; empty cancels"
	}
	_, _ = fmt.Fprintf(d.Stderr, "Target: ~/.config/dot/secrets/%s (chmod 0600, hidden input; %s)\n", name, note)
	raw, err := d.PromptFn("Enter value for " + name + ": ")
	if cerr := ctx.Err(); cerr != nil {
		return cerr
	}
	if err != nil || raw == "" {
		return errs.New(errs.CodeRuntime, name+": cancelled")
	}
	val, err := decodeSecret(name, []byte(raw))
	if err != nil {
		return err
	}
	if err := writeSecretAt(ctx, dirFD, name, []byte(val+"\n")); err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		return errs.New(errs.CodeRuntime, fmt.Sprintf("%s: failed to write secret: %v", name, err))
	}
	color := report.UseColor(d.Stdout, d.NoColor)
	_, err = fmt.Fprintf(d.Stdout, "%s: %s\n", report.Style(name, "bold", color), report.Style("saved (0600)", "pass", color))
	return err
}

func writeSecretAt(ctx context.Context, dirFD int, name string, content []byte) error {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	tmpName := "." + name + "." + hex.EncodeToString(nonce[:]) + ".tmp"
	fd, err := unix.Openat(dirFD, tmpName, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = unix.Unlinkat(dirFD, tmpName, 0)
		}
	}()
	f := os.NewFile(uintptr(fd), tmpName)
	if err := unix.Fchmod(fd, 0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.Renameat(dirFD, tmpName, dirFD, name); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// RunExec injects NAME into the child environment only and replaces the process.
func RunExec(name string, cmd []string, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if err := ValidateName(name); err != nil {
		return err
	}
	if len(cmd) == 0 {
		return errs.NewUsage("missing COMMAND after --")
	}
	executable, err := exec.LookPath(cmd[0])
	if err != nil {
		return errs.New(errs.CodeMissingTool, "required tools are missing: "+cmd[0])
	}
	val, _, err := resolveSecret(d.Home, name)
	if err != nil {
		return err
	}
	env := os.Environ()
	merged := make([]string, 0, len(env)+1)
	prefix := name + "="
	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			merged = append(merged, kv)
		}
	}
	merged = append(merged, prefix+val)
	// Restore default signal dispositions so child processes never inherit SIG_IGN.
	signal.Reset(syscall.SIGPIPE)
	if err := d.ExecFn(executable, cmd, merged); err != nil {
		return errs.New(errs.CodeRuntime, fmt.Sprintf("failed to execute %s: %v", cmd[0], err))
	}
	return nil
}
