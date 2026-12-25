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
	"github.com/fmind/dot/dot/internal/report"
)

const (
	signingPrivKey   = "~/.ssh/id_ed25519_signing"
	dotSecretsDir    = "~/.config/dot/secrets"    //nolint:gosec // G101: directory path, not a credential
	bfCredentialsDir = "~/.config/bf/credentials" //nolint:gosec // G101: directory path, not a credential
	pupConfigDir     = "~/.config/pup"
	sonarSecretsDir  = "~/.sonar/sonarqube-cli" //nolint:gosec // G101: directory path, not a credential
)

var (
	optionalSecrets = []string{
		"~/.private.fish",
		"~/.pi/agent/auth.json",
		"~/.pi/agent/mcp-auth.json",
		"~/.cache/huggingface/stored_tokens",
		"~/.cache/huggingface/token",
		"~/.config/chezmoi/key.txt",
		"~/.config/configstore/firebase-tools.json",
		"~/.config/gh/hosts.yml",
		"~/.config/antigravity/plugin-secrets.json",
		"~/.docker/config.json",
		"~/.gemini/antigravity-cli/antigravity-oauth-token",
		"~/.gemini/antigravity/mcp_oauth_tokens.json",
		"~/.gemini/oauth_creds.json",
		"~/.aws/credentials",
		"~/.databrickscfg",
		"~/.git-credentials",
		"~/.my.cnf",
		"~/.netrc",
		"~/.npmrc",
		"~/.pgpass",
		"~/.pypirc",
		"~/.terraform.d/credentials.tfrc.json",
		"~/.vault-token",
		"~/.kube/config",
	}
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
	info, err := os.Lstat(p) //nolint:gosec // G703: inspects configured local secret paths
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
	if cur&^0o600 == 0 {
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

func inspectSecretEntry(dirFD int, name string, fix, skipDirs bool) (failure string, repaired bool) {
	var st unix.Stat_t
	if err := unix.Fstatat(dirFD, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return "unable to inspect " + name, false
	}
	if skipDirs && st.Mode&unix.S_IFMT == unix.S_IFDIR {
		return "", false
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return name + ": not a regular file", false
	}
	if !fsx.IsCurrentUID(st.Uid) {
		return name + ": not owned by current user", false
	}
	cur := uint64(st.Mode & 0o7777)
	if cur&^0o600 == 0 {
		return "", false
	}
	if !fix {
		return fmt.Sprintf("%s: INSECURE permissions: %04o (expected 0600)", name, cur), false
	}
	if msg := fsx.RepairFileInDir(dirFD, name, os.FileMode(cur&0o777), 0o600); msg != "" {
		return fmt.Sprintf("%s: INSECURE permissions: %04o (%s; expected 0600)", name, cur, msg), false
	}
	return "", true
}

func inspectDirEntries(dirFD int, target string, fix bool, match func(string) bool, skipDirs bool) (failures []string, repaired bool) {
	names, rerr := fsx.ReadDirNamesFD(dirFD, target)
	if rerr != nil {
		return []string{"unable to list directory"}, false
	}
	slices.Sort(names)
	for _, name := range names {
		if !match(name) {
			continue
		}
		msg, fixed := inspectSecretEntry(dirFD, name, fix, skipDirs)
		if msg != "" {
			failures = append(failures, msg)
		}
		if fixed {
			repaired = true
		}
	}
	return failures, repaired
}

func inspectSecretDir(home, label, overridePath string, fix bool, match func(string) bool, skipDirs bool) CheckResult {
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
	entryFails, entryRepaired := inspectDirEntries(dirFD, target, fix, match, skipDirs)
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
	_, err := os.Lstat(p) //nolint:gosec // G703: checks local config/secret path existence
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
	for _, sec := range optionalSecrets {
		if lexists(fsx.ExpandPath(sec, home)) {
			results = append(results, inspectSecret(home, sec, "", fix))
		}
	}
	dotSec := fsx.ExpandPath(dotSecretsDir, home)
	if lexists(dotSec) {
		results = append(results, inspectSecretDir(home, dotSecretsDir, dotSec, fix, func(string) bool { return true }, false))
	}
	bfDir := fsx.ExpandPath(bfCredentialsDir, home)
	if lexists(bfDir) {
		results = append(results, inspectSecretDir(home, bfCredentialsDir, bfDir, fix, func(string) bool { return true }, true))
	}
	pupDir := fsx.ExpandPath(pupConfigDir, home)
	if lexists(pupDir) {
		results = append(results, inspectSecretDir(home, pupConfigDir, pupDir, fix, func(string) bool { return true }, true))
	}
	sonarDir := fsx.ExpandPath(sonarSecretsDir, home)
	if lexists(sonarDir) {
		results = append(results, inspectSecretDir(home, sonarSecretsDir, sonarDir, fix, func(n string) bool { return n == "tokens.json" }, false))
	}
	if customEnv := os.Getenv("SONARQUBE_CLI_KEYCHAIN_FILE"); customEnv != "" {
		defSonar := filepath.Clean(filepath.Join(sonarDir, "tokens.json"))
		customSonar := filepath.Clean(fsx.ExpandPath(customEnv, home))
		if customSonar != defSonar && lexists(customSonar) {
			results = append(results, inspectSecret(home, report.DisplayPathInHome(customSonar, home), customSonar, fix))
		}
	}
	cfgDir := fsx.ExpandPath("~/.config", home)
	seen := make(map[string]struct{})
	if entries, err := os.ReadDir(cfgDir); err == nil {
		for _, e := range entries {
			if e.Name() == "gws" || strings.HasPrefix(e.Name(), "gws-") {
				full := filepath.Join(cfgDir, e.Name())
				seen[filepath.Clean(full)] = struct{}{}
				results = append(results, inspectSecretDir(home, "~/.config/"+e.Name(), full, fix, isGWSSecretFile, true))
			}
		}
	}
	if os.Getenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR") != "" {
		custom := filepath.Clean(fsx.EnvPath("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", filepath.Join(cfgDir, "gws"), home))
		if _, dup := seen[custom]; !dup && lexists(custom) {
			results = append(results, inspectSecretDir(home, report.DisplayPathInHome(custom, home), custom, fix, isGWSSecretFile, true))
		}
	}
	return results
}
