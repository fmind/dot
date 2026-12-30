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
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/runctx"
)

const (
	maxSecretBytes = 65536
	secretsRel     = ".config/dot/secrets" //nolint:gosec // G101: directory path, not a credential
)

var nameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// CheckOptions configures secret.Check.
type CheckOptions struct {
	AsJSON bool
	Quiet  bool
}

// ListOptions configures secret.List.
type ListOptions struct {
	AsJSON bool
	Quiet  bool
}

// DeleteOptions configures secret.Delete.
type DeleteOptions struct {
	AsJSON bool
	Quiet  bool
}

// SetOptions configures optional prompt/exit hooks for secret.Set tests.
type SetOptions struct {
	PromptFn func(prompt string) (string, error)
	ExitFn   func(int)
}

// Entry describes one secret checked or listed by `dot secret`.
type Entry struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Source string `json:"source,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Error  string `json:"error,omitempty"`
}

type secretJSONReport struct {
	Mode    string  `json:"mode"`
	Passed  bool    `json:"passed"`
	Secrets []Entry `json:"secrets"`
}

func normalizeState(st *runctx.State) *runctx.State {
	if st == nil {
		return runctx.New(false, os.Stdin, os.Stdout, os.Stderr)
	}
	return st
}

func resolveStateHome(st *runctx.State) (string, error) {
	return st.ResolveHome()
}

// IsNameSyntax reports whether name matches the allowed uppercase env-var syntax.
func IsNameSyntax(name string) bool {
	return nameRe.MatchString(name)
}

// ValidateName enforces uppercase env-var syntax.
func ValidateName(name string) error {
	if !IsNameSyntax(name) {
		return errs.NewUsage("NAME: expected an uppercase environment variable name")
	}
	return nil
}

func decodeSecret(name string, raw []byte) (string, error) {
	if len(raw) > maxSecretBytes+2 {
		return "", errors.New(name + ": personal secret exceeds 64 KiB")
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "", errors.New(name + ": personal secret contains a NUL byte")
	}
	if !utf8.Valid(raw) {
		return "", errors.New(name + ": personal secret is not valid UTF-8")
	}
	val := strings.TrimRight(string(raw), "\r\n")
	if len(val) > maxSecretBytes {
		return "", errors.New(name + ": personal secret exceeds 64 KiB")
	}
	if val == "" || strings.ContainsAny(val, "\r\n") {
		return "", errors.New(name + ": personal secret is empty or contains a line break")
	}
	return val, nil
}

func validateAndDedupeNames(names []string) ([]string, error) {
	deduped := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		if err := ValidateName(n); err != nil {
			return nil, err
		}
		if _, ok := seen[n]; !ok {
			seen[n] = struct{}{}
			deduped = append(deduped, n)
		}
	}
	return deduped, nil
}

func secretsDirPath(home string, lookupEnv func(string) (string, bool)) string {
	getenv := os.Getenv
	if lookupEnv != nil {
		getenv = func(k string) string {
			v, _ := lookupEnv(k)
			return v
		}
	}
	if fsx.IsRealHomeWith(home, getenv) {
		if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" && filepath.IsAbs(xdg) {
			return filepath.Join(xdg, "dot", "secrets")
		}
	}
	return filepath.Join(home, secretsRel)
}

func openSecretsDir(home, name string, create bool, lookupEnv func(string) (string, bool)) (int, error) {
	secretsDir := secretsDirPath(home, lookupEnv)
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
			return -1, fmt.Errorf("%s: cannot read personal secret; configure ~/.config/dot/secrets/%s: %w", name, name, os.ErrNotExist)
		}
		return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
	}
	if uint64(st.Mode&0o7777)&^0o700 != 0 {
		_ = unix.Close(fd)
		return -1, errors.New(name + ": personal secret directory must be an owner-only directory (chmod 700)")
	}
	return fd, nil
}

func readSecretFile(home, name string, lookupEnv func(string) (string, bool)) (string, error) {
	dirFD, err := openSecretsDir(home, name, false, lookupEnv)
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
	f := os.NewFile(uintptr(fd), name)
	defer func() { _ = f.Close() }()

	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return "", errors.New(name + ": personal secret must be an owner-only regular file (chmod 600)")
	}
	mode := uint64(st.Mode & 0o7777)
	if st.Mode&unix.S_IFMT != unix.S_IFREG || !fsx.IsCurrentUID(st.Uid) || (mode != 0o600 && mode != 0o400) {
		return "", errors.New(name + ": personal secret must be an owner-only regular file (chmod 600)")
	}
	// Allow up to 2 trailing line-break bytes (\r\n) after a 64 KiB secret.
	raw, rerr := io.ReadAll(io.LimitReader(f, maxSecretBytes+3))
	if rerr != nil {
		return "", errors.New(name + ": cannot read personal secret")
	}
	return decodeSecret(name, raw)
}

func resolveSecret(home, name string, lookupEnv func(string) (string, bool)) (val, source string, err error) {
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	if val, ok := lookupEnv(name); ok {
		if len(val) > maxSecretBytes {
			return "", "", errors.New(name + ": personal secret exceeds 64 KiB")
		}
		if !utf8.ValidString(val) {
			return "", "", errors.New(name + ": personal secret is not valid UTF-8")
		}
		if val == "" || strings.ContainsAny(val, "\r\n") {
			return "", "", errors.New(name + ": credential is empty or contains a line break; no personal fallback was used")
		}
		return val, "env", nil
	}
	val, err = readSecretFile(home, name, lookupEnv)
	if err != nil {
		return "", "", err
	}
	return val, "file", nil
}

// Resolve validates name and returns its value and source ("env" or "file") without printing it.
// A nil lookupEnv defaults to os.LookupEnv.
func Resolve(home, name string, lookupEnv func(string) (string, bool)) (val, source string, err error) {
	if err := ValidateName(name); err != nil {
		return "", "", err
	}
	resolvedHome, err := fsx.ResolveHome(home)
	if err != nil {
		return "", "", err
	}
	return resolveSecret(resolvedHome, name, lookupEnv)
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
