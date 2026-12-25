// Package secret manages scoped secret storage, checks, listings, atomic deletion, and child execution.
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
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	Home      string
	NoColor   bool
	ColorMode report.ColorMode
	ExecFn    func(argv0 string, argv, envv []string) error
	PromptFn  func(prompt string) (string, error)
}

func (d Deps) effectiveColorMode() report.ColorMode {
	if d.NoColor {
		return report.ColorNever
	}
	if d.ColorMode != "" {
		return d.ColorMode
	}
	return report.ColorAuto
}

// Entry describes one secret checked or listed by `dot secret`.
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
		return "", errors.New(name + ": personal secret exceeds 64 KiB")
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "", errors.New(name + ": personal secret contains a NUL byte")
	}
	if !utf8.Valid(raw) {
		return "", errors.New(name + ": personal secret is not valid UTF-8")
	}
	val := strings.TrimRight(string(raw), "\r\n")
	if val == "" || strings.ContainsAny(val, "\r\n") {
		return "", errors.New(name + ": personal secret is empty or contains a line break")
	}
	return val, nil
}

func openSecretsDir(home, name string, create bool) (int, error) {
	secretsDir := filepath.Join(home, secretsRel)
	if err := fsx.RejectSymlinkPath(secretsDir, home, "secret directory"); err != nil {
		return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
	}
	if create {
		if err := os.MkdirAll(secretsDir, 0o700); err != nil {
			return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
		}
	}
	fd, st, err := fsx.OpenOwnedDir(secretsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return -1, errors.New(name + ": cannot read personal secret; configure ~/.config/dot/secrets/" + name)
		}
		return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
	}
	if uint64(st.Mode&0o7777)&^0o700 != 0 {
		_ = unix.Close(fd)
		return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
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
			return "", errors.New(name + ": cannot read personal secret; configure ~/.config/dot/secrets/" + name)
		}
		return "", errors.New(name + ": personal secret must be an owner-only regular file (chmod 600)")
	}
	defer func() { _ = unix.Close(fd) }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "", errors.New(name + ": personal secret must be an owner-only regular file (chmod 600)")
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || !fsx.IsCurrentUID(st.Uid) || uint64(st.Mode&0o7777)&^0o600 != 0 {
		return "", errors.New(name + ": personal secret must be an owner-only regular file (chmod 600)")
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
			return "", errors.New(name + ": cannot read personal secret")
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
			return "", "", errors.New(name + ": credential is empty or contains a line break; no personal fallback was used")
		}
		return val, "env", nil
	}
	val, err = readSecretFile(home, name)
	if err != nil {
		return "", "", err
	}
	return val, "file", nil
}

// Resolve validates name and returns its value and source ("env" or "file") without printing it.
func Resolve(home, name string) (val, source string, err error) {
	if err := ValidateName(name); err != nil {
		return "", "", err
	}
	resolvedHome, err := fsx.ResolveHome(home)
	if err != nil {
		return "", "", err
	}
	return resolveSecret(resolvedHome, name)
}

// Check validates presence and permissions for names without ever printing values.
func Check(names []string, asJSON bool, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret check [-j|--json] NAME [NAME...]")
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
	color := report.UseColorMode(d.Stdout, d.effectiveColorMode())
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
		return errors.New("personal secret directory must be an owner-only directory (chmod 700)")
	}
	defer func() { _ = unix.Close(dirFD) }()
	if uint64(dirSt.Mode&0o7777)&^0o700 != 0 {
		return errors.New("personal secret directory must be an owner-only directory (chmod 700)")
	}
	names, rerr := fsx.ReadDirNamesFD(dirFD, secretsDir)
	if rerr != nil {
		return errors.New("unable to list personal secret directory")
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
			ColorMode: d.effectiveColorMode(),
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
		return errors.New(name + ": interactive terminal required; run 'dot secret set " + name + "' in your terminal")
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
			return errors.New(name + ": unable to inspect secret file")
		}
		exists = false
	}
	if exists {
		if st.Mode&unix.S_IFMT != unix.S_IFREG {
			return errors.New(name + ": secret file must be a regular file")
		}
		if !fsx.IsCurrentUID(st.Uid) {
			return errors.New(name + ": personal secret must be owned by current user")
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
		return errors.New(name + ": cancelled")
	}
	val, err := decodeSecret(name, []byte(raw))
	if err != nil {
		return err
	}
	if err := writeSecretAt(ctx, dirFD, name, []byte(val+"\n")); err != nil {
		if errors.Is(err, context.Canceled) {
			return err
		}
		return fmt.Errorf("%s: failed to write secret: %w", name, err)
	}
	color := report.UseColorMode(d.Stdout, d.effectiveColorMode())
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
	_ = unix.Fsync(dirFD)
	return nil
}

func handleDeleteDirError(names []string, dirErr error, asJSON bool, d Deps) error {
	isMissing := strings.Contains(dirErr.Error(), "cannot read personal secret")
	entries := make([]Entry, 0, len(names))
	for _, n := range names {
		if !asJSON {
			if isMissing {
				return errs.NewNotFound(n+": secret not found", "List stored secrets with `dot secret list`.")
			}
			return dirErr
		}
		status, msg := "error", dirErr.Error()
		if isMissing {
			status, msg = "not_found", n+": secret not found"
		}
		entries = append(entries, Entry{Name: n, Status: status, Error: msg})
	}
	return emitDelete(d, entries, false, asJSON)
}

func handleDeleteValidationFailure(valEntries []Entry, asJSON bool, d Deps) error {
	if !asJSON {
		for _, e := range valEntries {
			if e.Status != "ok" {
				return deleteEntryError(e)
			}
		}
	}
	out := make([]Entry, len(valEntries))
	for i, e := range valEntries {
		if e.Status == "ok" {
			out[i] = Entry{Name: e.Name, Status: "skipped", Error: "aborted because another requested secret failed validation"}
			continue
		}
		out[i] = e
	}
	return emitDelete(d, out, false, true)
}

// Delete removes stored secret files in ~/.config/dot/secrets without reading values.
func Delete(names []string, asJSON bool, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret delete [-j|--json] NAME [NAME...]")
	}
	deduped := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		if err := ValidateName(n); err != nil {
			return err
		}
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			deduped = append(deduped, n)
		}
	}
	dirFD, dirErr := openSecretsDir(d.Home, deduped[0], false)
	if dirErr != nil {
		return handleDeleteDirError(deduped, dirErr, asJSON, d)
	}
	defer func() { _ = unix.Close(dirFD) }()
	valEntries, allValid := validateAllDeleteEntries(dirFD, deduped)
	if !allValid {
		return handleDeleteValidationFailure(valEntries, asJSON, d)
	}
	entries := make([]Entry, 0, len(deduped))
	passed := true
	for _, n := range deduped {
		entry := deleteOneAt(dirFD, n)
		if entry.Status != "deleted" {
			passed = false
			if !asJSON {
				return deleteEntryError(entry)
			}
		}
		entries = append(entries, entry)
	}
	return emitDelete(d, entries, passed, asJSON)
}

func deleteEntryError(entry Entry) error {
	if entry.Status == "not_found" {
		return errs.NewNotFound(entry.Error, "List stored secrets with `dot secret list`.")
	}
	return errors.New(entry.Error)
}

func validateAllDeleteEntries(dirFD int, names []string) ([]Entry, bool) {
	entries := make([]Entry, len(names))
	allValid := true
	for i, n := range names {
		if entry := validateDeleteAt(dirFD, n); entry != nil {
			entries[i] = *entry
			allValid = false
		} else {
			entries[i] = Entry{Name: n, Status: "ok"}
		}
	}
	return entries, allValid
}

func validateDeleteAt(dirFD int, name string) *Entry {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Entry{Name: name, Status: "not_found", Error: name + ": secret not found"}
		}
		return &Entry{Name: name, Status: "error", Error: name + ": unable to inspect secret file"}
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return &Entry{Name: name, Status: "invalid", Error: name + ": secret file must be a regular file"}
	}
	if !fsx.IsCurrentUID(st.Uid) {
		return &Entry{Name: name, Status: "insecure", Error: name + ": personal secret must be owned by current user"}
	}
	return nil
}

func deleteOneAt(dirFD int, name string) Entry {
	if errEntry := validateDeleteAt(dirFD, name); errEntry != nil {
		return *errEntry
	}
	if err := unix.Unlinkat(dirFD, name, 0); err != nil {
		return Entry{Name: name, Status: "error", Error: name + ": failed to delete secret: " + err.Error()}
	}
	_ = unix.Fsync(dirFD)
	return Entry{Name: name, Status: "deleted"}
}

func emitDelete(d Deps, entries []Entry, passed, asJSON bool) error {
	if asJSON {
		if err := report.WriteJSON(d.Stdout, struct {
			Mode    string  `json:"mode"`
			Passed  bool    `json:"passed"`
			Secrets []Entry `json:"secrets"`
		}{Mode: "delete", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	color := report.UseColorMode(d.Stdout, d.effectiveColorMode())
	for _, e := range entries {
		if _, err := fmt.Fprintf(d.Stdout, "%s: %s\n", report.Style(e.Name, "bold", color), report.Style("deleted", "pass", color)); err != nil {
			return err
		}
	}
	return nil
}

// RunExec injects NAME into the child environment only and replaces the process.
func RunExec(name string, cmd []string, d Deps) error {
	return RunExecMany([]string{name}, cmd, d)
}

// RunExecMany injects one or more secrets into the child environment only and replaces the process.
func RunExecMany(names, cmd []string, d Deps) error {
	if err := resolveHome(&d); err != nil {
		return err
	}
	defaultDeps(&d)
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret exec NAME [NAME...] -- COMMAND [ARGS...]")
	}
	deduped := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		if err := ValidateName(n); err != nil {
			return err
		}
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			deduped = append(deduped, n)
		}
	}
	if len(cmd) == 0 {
		return errs.NewUsage("missing COMMAND after --")
	}
	executable, err := exec.LookPath(cmd[0])
	if err != nil {
		return errors.New("required tools are missing: " + cmd[0])
	}
	resolved := make(map[string]string, len(deduped))
	for _, n := range deduped {
		val, _, err := resolveSecret(d.Home, n)
		if err != nil {
			return err
		}
		resolved[n] = val
	}
	env := os.Environ()
	merged := make([]string, 0, len(env)+len(deduped))
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if ok {
			if _, replace := resolved[key]; replace {
				continue
			}
		}
		merged = append(merged, kv)
	}
	for _, n := range deduped {
		merged = append(merged, n+"="+resolved[n])
	}
	// Restore default signal dispositions so child processes never inherit caught or ignored signals.
	signal.Reset(syscall.SIGPIPE, os.Interrupt, syscall.SIGTERM)
	if err := d.ExecFn(executable, cmd, merged); err != nil {
		return fmt.Errorf("failed to execute %s: %w", cmd[0], err)
	}
	return nil
}
