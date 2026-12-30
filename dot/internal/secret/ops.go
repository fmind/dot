package secret

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runctx"
)

// Check validates presence and permissions for names without ever printing values.
func Check(st *runctx.State, names []string, opts CheckOptions) error {
	st = normalizeState(st)
	home, err := resolveStateHome(st)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret check [-j|--json] [-q|--quiet] NAME [NAME...]")
	}
	deduped, err := validateAndDedupeNames(names)
	if err != nil {
		return err
	}
	entries := make([]Entry, 0, len(deduped))
	passed := true
	for _, n := range deduped {
		_, src, err := resolveSecret(home, n, st.LookupEnv)
		if err != nil {
			passed = false
			if !opts.AsJSON {
				return err
			}
			entries = append(entries, Entry{Name: n, Status: "error", Error: err.Error()})
			continue
		}
		if opts.Quiet {
			continue
		}
		entries = append(entries, Entry{Name: n, Status: "ok", Source: src})
	}
	if opts.AsJSON {
		if err := report.WriteJSON(st.Stdout, secretJSONReport{Mode: "check", Passed: passed, Secrets: entries}); err != nil {
			return err
		}
		if !passed {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}
	if opts.Quiet {
		return nil
	}
	color := st.UseColor(st.Stdout)
	for _, e := range entries {
		line := report.Style(e.Name, "bold", color) + ": " + report.Style("ok", "pass", color) + " (" + e.Source + ")\n"
		if _, err := io.WriteString(st.Stdout, line); err != nil {
			return err
		}
	}
	return nil
}

// List inspects stored secret file names and permissions without opening secret contents.
func List(st *runctx.State, opts ListOptions) error {
	st = normalizeState(st)
	home, err := resolveStateHome(st)
	if err != nil {
		return err
	}
	dirFD, err := openSecretsDir(home, "secrets", false, st.LookupEnv)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return emitList(st, []Entry{}, true, opts)
		}
		return errors.New("personal secret directory must be an owner-only directory (chmod 700)")
	}
	defer func() { _ = unix.Close(dirFD) }()
	names, rerr := fsx.ReadDirNamesFD(dirFD, secretsRel)
	if rerr != nil {
		return errors.New("unable to list personal secret directory")
	}
	slices.Sort(names)
	entries := make([]Entry, 0, len(names))
	passed := true
	for _, name := range names {
		if name == ".DS_Store" {
			continue
		}
		var finfo unix.Stat_t
		if err := unix.Fstatat(dirFD, name, &finfo, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "invalid", Error: "unable to inspect entry"})
			continue
		}
		mode := uint64(finfo.Mode & 0o7777)
		modeStr := fmt.Sprintf("%04o", mode)
		if finfo.Mode&unix.S_IFMT != unix.S_IFREG {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "invalid", Mode: modeStr, Error: "not a regular file"})
			continue
		}
		if !fsx.IsCurrentUID(finfo.Uid) {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "insecure", Mode: modeStr, Error: "not owned by current user"})
			continue
		}
		if mode != 0o600 && mode != 0o400 {
			passed = false
			entries = append(entries, Entry{Name: name, Status: "insecure", Mode: modeStr, Error: "expected 0600 or 0400"})
			continue
		}
		if !opts.Quiet {
			entries = append(entries, Entry{Name: name, Status: "ok", Mode: modeStr})
		}
	}
	return emitList(st, entries, passed, opts)
}

// Set stores one validated secret in ~/.config/dot/secrets/NAME (0600) via hidden TTY input.
func Set(ctx context.Context, st *runctx.State, name string, opts SetOptions) error {
	st = normalizeState(st)
	home, err := resolveStateHome(st)
	if err != nil {
		return err
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	if !report.IsReaderTTY(st.Stdin) || !report.IsTTY(st.Stderr) {
		return errors.New(name + ": interactive terminal required; run 'dot secret set " + name + "' in your terminal")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dirFD, err := openSecretsDir(home, name, true, st.LookupEnv)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dirFD) }()

	var finfo unix.Stat_t
	exists := true
	if err := unix.Fstatat(dirFD, name, &finfo, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return errors.New(name + ": unable to inspect secret file")
		}
		exists = false
	}
	if exists {
		if finfo.Mode&unix.S_IFMT != unix.S_IFREG {
			return errors.New(name + ": secret file must be a regular file")
		}
		if !fsx.IsCurrentUID(finfo.Uid) {
			return errors.New(name + ": personal secret must be owned by current user")
		}
	}
	note := "new file; empty cancels"
	if exists {
		note = "replaces existing; empty cancels"
	}
	promptFn := opts.PromptFn
	if promptFn == nil {
		promptFn = promptPasswordWithCancel(ctx, st.Stdin, st.Stderr, opts.ExitFn)
	}
	_, _ = fmt.Fprintf(st.Stderr, "Target: ~/.config/dot/secrets/%s (chmod 0600, hidden input; %s)\n", name, note)
	raw, err := promptFn("Enter value for " + name + ": ")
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
	color := st.UseColor(st.Stdout)
	_, err = fmt.Fprintf(st.Stdout, "%s: %s\n", report.Style(name, "bold", color), report.Style("saved (0600)", "pass", color))
	return err
}

func handleDeleteDirError(names []string, dirErr error, st *runctx.State, opts DeleteOptions) error {
	isMissing := errors.Is(dirErr, os.ErrNotExist)
	entries := make([]Entry, 0, len(names))
	firstPrefix := ""
	if len(names) > 0 {
		firstPrefix = names[0] + ": "
	}
	for _, n := range names {
		if !opts.AsJSON {
			if isMissing {
				return errs.NewNotFound(n+": secret not found", "List stored secrets with `dot secret list`.")
			}
			return dirErr
		}
		status, msg := "error", dirErr.Error()
		if suffix, ok := strings.CutPrefix(msg, firstPrefix); ok && firstPrefix != "" {
			msg = n + ": " + suffix
		}
		if isMissing {
			status, msg = "not_found", n+": secret not found"
		}
		entries = append(entries, Entry{Name: n, Status: status, Error: msg})
	}
	return emitDelete(st, entries, false, opts)
}

func handleDeleteValidationFailure(valEntries []Entry, st *runctx.State, opts DeleteOptions) error {
	if !opts.AsJSON {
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
	return emitDelete(st, out, false, DeleteOptions{AsJSON: true, Quiet: opts.Quiet})
}

// Delete removes stored secret files in ~/.config/dot/secrets without reading values.
func Delete(st *runctx.State, names []string, opts DeleteOptions) error {
	st = normalizeState(st)
	home, err := resolveStateHome(st)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret delete [-j|--json] [-q|--quiet] NAME [NAME...]")
	}
	deduped, err := validateAndDedupeNames(names)
	if err != nil {
		return err
	}
	dirFD, dirErr := openSecretsDir(home, deduped[0], false, st.LookupEnv)
	if dirErr != nil {
		return handleDeleteDirError(deduped, dirErr, st, opts)
	}
	defer func() { _ = unix.Close(dirFD) }()
	valEntries, allValid := validateAllDeleteEntries(dirFD, deduped)
	if !allValid {
		return handleDeleteValidationFailure(valEntries, st, opts)
	}
	entries := make([]Entry, 0, len(deduped))
	passed := true
	for _, n := range deduped {
		entry := deleteOneAt(dirFD, n)
		if entry.Status != "deleted" {
			passed = false
			if !opts.AsJSON {
				return deleteEntryError(entry)
			}
			entries = append(entries, entry)
			continue
		}
		if !opts.Quiet {
			entries = append(entries, entry)
		}
	}
	return emitDelete(st, entries, passed, opts)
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

// RunExec injects NAME into the child environment only and replaces the process.
func RunExec(st *runctx.State, name string, cmd []string) error {
	return RunExecMany(st, []string{name}, cmd)
}

func lookExecutableIn(pathEnv, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if strings.ContainsRune(name, '/') {
		if fsx.IsExecutableRegular(name) {
			return name, true
		}
		return "", false
	}
	return fsx.LookInPath(name, pathEnv)
}

// RunExecMany injects one or more secrets into the child environment only and replaces the process.
func RunExecMany(st *runctx.State, names, cmd []string) error {
	st = normalizeState(st)
	home, err := resolveStateHome(st)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errs.NewUsage("usage: dot secret exec NAME [NAME...] -- COMMAND [ARGS...]")
	}
	deduped, err := validateAndDedupeNames(names)
	if err != nil {
		return err
	}
	if len(cmd) == 0 {
		return errs.NewUsage("missing COMMAND after --")
	}
	executable, ok := lookExecutableIn(st.Getenv("PATH"), cmd[0])
	if !ok {
		return errors.New("required tools are missing: " + cmd[0])
	}
	resolved := make(map[string]string, len(deduped))
	for _, n := range deduped {
		val, _, err := resolveSecret(home, n, st.LookupEnv)
		if err != nil {
			return err
		}
		resolved[n] = val
	}
	env := st.Environ()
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
	if err := st.Exec(executable, cmd, merged); err != nil {
		return fmt.Errorf("failed to execute %s: %w", cmd[0], err)
	}
	return nil
}
