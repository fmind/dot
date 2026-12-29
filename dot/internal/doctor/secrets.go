package doctor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	signingPrivKey    = "~/.ssh/id_ed25519_signing"
	maxSecretDirDepth = 4
)

var (
	gwsSecretSuffixes = map[string]struct{}{".enc": {}, ".json": {}, ".key": {}, ".pem": {}}
	gwsSecretKeywords = []string{"cred", "key", "secret", "token"}
)

func inspectSecret(home, label, overridePath string, fix bool) CheckResult {
	p := overridePath
	if p == "" {
		p = fsx.ExpandPath(label, home)
	}
	if err := fsx.RejectSymlinkPath(p, home, "secret file"); err != nil {
		return CheckResult{Name: label, Status: "fail", Details: err.Error(), Condition: "insecure"}
	}
	info, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CheckResult{Name: label, Status: "warn", Details: "MISSING", Condition: "missing"}
		}
		return CheckResult{Name: label, Status: "fail", Details: "unable to inspect file", Condition: "broken"}
	}
	if !info.Mode().IsRegular() {
		return CheckResult{Name: label, Status: "fail", Details: "not a regular file", Condition: "insecure"}
	}
	if !fsx.IsOwnedByCurrentUser(info) {
		return CheckResult{Name: label, Status: "fail", Details: "not owned by current user", Condition: "insecure"}
	}
	cur := uint64(info.Mode().Perm())
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		cur = uint64(st.Mode & 0o7777)
	}
	if cur&^0o600 == 0 && cur != 0 {
		return CheckResult{Name: label, Status: "pass", Details: fmt.Sprintf("secure (permissions: %04o)", cur), Condition: "healthy"}
	}
	if !fix {
		return CheckResult{Name: label, Status: "fail", Details: fmt.Sprintf("INSECURE permissions: %04o (expected 0600)", cur), Condition: "insecure"}
	}
	if msg := fsx.RepairRegularFile(p, os.FileMode(cur&0o777), 0o600); msg != "" {
		if strings.HasPrefix(msg, "repair failed") {
			return CheckResult{Name: label, Status: "fail", Details: fmt.Sprintf("INSECURE permissions: %04o (%s; expected 0600)", cur, msg), Condition: "insecure"}
		}
		return CheckResult{Name: label, Status: "fail", Details: msg, Condition: "insecure"}
	}
	return CheckResult{Name: label, Status: "pass", Details: "repaired (permissions: 0600)", Condition: "healthy"}
}

func isGWSSecretFile(name string) bool {
	low := strings.ToLower(name)
	if _, ok := gwsSecretSuffixes[filepath.Ext(low)]; ok {
		return true
	}
	for _, kw := range gwsSecretKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func inspectSecretEntry(dirFD int, displayName, entryName string, fix bool) (failures []string, repaired bool) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFD, entryName, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return []string{"unable to inspect " + displayName}, false
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return []string{displayName + ": not a regular file"}, false
	}
	if !fsx.IsCurrentUID(st.Uid) {
		return []string{displayName + ": not owned by current user"}, false
	}
	cur := uint64(st.Mode & 0o7777)
	if cur&^0o600 == 0 && cur != 0 {
		return nil, false
	}
	if !fix {
		return []string{fmt.Sprintf("%s: INSECURE permissions: %04o (expected 0600)", displayName, cur)}, false
	}
	if msg := fsx.RepairFileInDir(dirFD, entryName, os.FileMode(cur&0o777), 0o600); msg != "" {
		return []string{fmt.Sprintf("%s: INSECURE permissions: %04o (%s; expected 0600)", displayName, cur, msg)}, false
	}
	return nil, true
}

func inspectSecretSubdir(parentFD int, displayName, entryName, target string, fix bool, depth int, match func(string) bool) (failures []string, repaired bool) {
	if depth > maxSecretDirDepth {
		return []string{displayName + ": directory nesting exceeds audit depth"}, false
	}
	subFD, err := unix.Openat(parentFD, entryName, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return []string{displayName + ": unable to inspect subdirectory"}, false
	}
	defer func() { _ = unix.Close(subFD) }()
	var st unix.Stat_t
	if err := unix.Fstat(subFD, &st); err != nil {
		return []string{displayName + ": unable to stat subdirectory"}, false
	}
	if !fsx.IsCurrentUID(st.Uid) {
		return []string{displayName + ": not owned by current user"}, false
	}
	dirMode := uint64(st.Mode & 0o7777)
	if dirMode&^0o700 != 0 {
		if !fix {
			failures = append(failures, fmt.Sprintf("%s: INSECURE permissions: %04o (expected 0700)", displayName, dirMode))
		} else if err := unix.Fchmod(subFD, 0o700); err != nil {
			failures = append(failures, fmt.Sprintf("%s: INSECURE permissions: %04o (repair failed; expected 0700)", displayName, dirMode))
		} else {
			repaired = true
		}
	}
	subFails, subRepaired := inspectDirEntries(subFD, target, displayName, fix, match, true, depth)
	return append(failures, subFails...), repaired || subRepaired
}

func inspectDirEntries(dirFD int, target, prefix string, fix bool, match func(string) bool, recurse bool, depth int) (failures []string, repaired bool) {
	names, rerr := fsx.ReadDirNamesFD(dirFD, target)
	if rerr != nil {
		return []string{"unable to list directory"}, false
	}
	slices.Sort(names)
	for _, name := range names {
		display := name
		if prefix != "" {
			display = prefix + "/" + name
		}
		var st unix.Stat_t
		if recurse && unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW) == nil && st.Mode&unix.S_IFMT == unix.S_IFDIR {
			entryFails, fixed := inspectSecretSubdir(dirFD, display, name, filepath.Join(target, name), fix, depth+1, match)
			failures = append(failures, entryFails...)
			repaired = repaired || fixed
			continue
		}
		if !match(name) {
			continue
		}
		entryFails, fixed := inspectSecretEntry(dirFD, display, name, fix)
		failures = append(failures, entryFails...)
		repaired = repaired || fixed
	}
	return failures, repaired
}

func inspectSecretDir(home, label, overridePath string, fix bool, match func(string) bool, recurse bool) CheckResult {
	target := overridePath
	if target == "" {
		target = fsx.ExpandPath(label, home)
	}
	if err := fsx.RejectSymlinkPath(target, home, "secret directory"); err != nil {
		return CheckResult{Name: label, Status: "fail", Details: err.Error(), Condition: "insecure"}
	}
	dirFD, dirSt, err := fsx.OpenOwnedDir(target)
	if err != nil {
		switch {
		case errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP):
			return CheckResult{Name: label, Status: "fail", Details: "not a directory", Condition: "insecure"}
		case errors.Is(err, fsx.ErrOwnership):
			return CheckResult{Name: label, Status: "fail", Details: "not owned by current user", Condition: "insecure"}
		default:
			return CheckResult{Name: label, Status: "fail", Details: "unable to inspect directory", Condition: "broken"}
		}
	}
	defer func() { _ = unix.Close(dirFD) }()

	repaired := false
	var failures []string
	dirMode := uint64(dirSt.Mode & 0o7777)
	if dirMode&^0o700 != 0 {
		if !fix {
			failures = append(failures, fmt.Sprintf("INSECURE permissions: %04o (expected 0700)", dirMode))
		} else if err := unix.Fchmod(dirFD, 0o700); err != nil {
			failures = append(failures, fmt.Sprintf("INSECURE permissions: %04o (repair failed; expected 0700)", dirMode))
		} else {
			repaired = true
		}
	}
	entryFails, entryRepaired := inspectDirEntries(dirFD, target, "", fix, match, recurse, 0)
	failures = append(failures, entryFails...)
	repaired = repaired || entryRepaired
	if len(failures) > 0 {
		return CheckResult{Name: label, Status: "fail", Details: strings.Join(failures, "; "), Condition: "insecure"}
	}
	if repaired {
		return CheckResult{Name: label, Status: "pass", Details: "repaired (permissions: 0700/0600)", Condition: "healthy"}
	}
	return CheckResult{Name: label, Status: "pass", Details: fmt.Sprintf("secure (permissions: %04o)", dirMode), Condition: "healthy"}
}

func lexists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func appendSigningKeyChecks(results []CheckResult, home, label, overridePath string, fix bool) []CheckResult {
	priv := overridePath
	if priv == "" {
		priv = fsx.ExpandPath(label, home)
	}
	results = append(results, inspectSecret(home, label, overridePath, fix))
	if info, err := os.Lstat(priv); err == nil && info.Mode().IsRegular() && !lexists(priv+".pub") {
		results = append(results, CheckResult{Name: label + ".pub", Status: "warn", Details: "MISSING", Condition: "missing"})
	}
	return results
}

func appendExtraSigningKeys(results []CheckResult, home string, fix bool) []CheckResult {
	sshDir := fsx.ExpandPath("~/.ssh", home)
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		return results
	}
	var extra []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, "id_ed25519_signing_") && !strings.HasSuffix(name, ".pub") {
			extra = append(extra, name)
		}
	}
	slices.Sort(extra)
	for _, name := range extra {
		results = appendSigningKeyChecks(results, home, "~/.ssh/"+name, filepath.Join(sshDir, name), fix)
	}
	return results
}

func secretResults(home string, fix bool) []CheckResult {
	results := appendExtraSigningKeys(appendSigningKeyChecks(nil, home, signingPrivKey, "", fix), home, fix)
	for _, target := range policy.ResolveDoctorSecretFiles(home) {
		if !lexists(target.Path) {
			continue
		}
		label := target.Label
		if label == "" {
			label = report.DisplayPathInHome(target.Path, home)
		}
		results = append(results, inspectSecret(home, label, target.Path, fix))
	}
	for _, dirTarget := range policy.ResolveDoctorSecretDirs(home) {
		if !lexists(dirTarget.Path) {
			continue
		}
		label := dirTarget.Label
		if label == "" {
			label = report.DisplayPathInHome(dirTarget.Path, home)
		}
		match := func(string) bool { return true }
		if dirTarget.MatchFile != "" {
			matchName := dirTarget.MatchFile
			match = func(n string) bool { return n == matchName }
		}
		results = append(results, inspectSecretDir(home, label, dirTarget.Path, fix, match, dirTarget.Recurse))
	}
	for _, gwsDir := range policy.ResolveDoctorGWSDirs(home) {
		if !lexists(gwsDir.Path) {
			continue
		}
		label := gwsDir.Label
		if label == "" {
			label = report.DisplayPathInHome(gwsDir.Path, home)
		}
		results = append(results, inspectSecretDir(home, label, gwsDir.Path, fix, isGWSSecretFile, true))
	}
	return results
}
