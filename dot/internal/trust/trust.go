package trust

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/repo"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
	"github.com/fmind/dot/dot/internal/sync"
)

// Schema is the versioned JSON schema identifier for `dot trust --json`.
const Schema = "dot.trust/v1"

const (
	agySettingsRel    = ".gemini/antigravity-cli/settings.json"
	copilotConfigRel  = ".copilot/config.json"
	piTrustRel        = ".pi/agent/trust.json"
	originTimeout     = 10 * time.Second
	originConcurrency = 8
)

var (
	copilotCommentRe  = regexp.MustCompile(`^\s*//`)
	githubRepoPathRe  = regexp.MustCompile(`^([A-Za-z0-9-]+)/[^/]+/?$`)
	githubSCPOriginRe = regexp.MustCompile(`(?i)^[^@/:]+@github\.com:(.+)$`)
	slugSanitizeRe    = regexp.MustCompile(`[^a-z0-9-.:]+`)
)

// Options configures `dot trust`.
type Options struct {
	Targets []string
	Check   bool
	DryRun  bool
	AsJSON  bool
	Quiet   bool
}

type folderReport struct {
	Path      string   `json:"path"`
	Status    string   `json:"status"`
	Harnesses []string `json:"harnesses,omitempty"`
	Missing   []string `json:"missing,omitempty"`
}

type trustJSONReport struct {
	Schema    string         `json:"schema"`
	Mode      string         `json:"mode"`
	Passed    bool           `json:"passed"`
	Harnesses []string       `json:"harnesses"`
	Folders   []folderReport `json:"folders"`
	Skipped   []string       `json:"skipped"`
	Projects  []string       `json:"projects,omitempty"`
}

func readTrustText(p string) (string, error) {
	if _, _, err := fsx.LstatRegular(p, "trust file"); err != nil {
		return "", err
	}
	// #nosec G304 -- validated regular trust file path.
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("failed to read trust file %s: %v", p, err))
	}
	if !utf8.Valid(data) {
		return "", errs.New(errs.CodeRuntime, p+" is not valid UTF-8")
	}
	return string(data), nil
}

func writeTrustText(p, text, home string, mode os.FileMode, hasMode bool) error {
	if err := fsx.RejectSymlinkPath(filepath.Dir(p), home, "trust directory"); err != nil {
		return err
	}
	info, exists, err := fsx.LstatRegular(p, "trust file")
	if err != nil {
		return err
	}
	fileMode := os.FileMode(0o600)
	if hasMode {
		fileMode = mode
	} else if exists {
		fileMode = info.Mode().Perm()
	}
	if err := fsx.WriteAtomicFile(p, []byte(text), fileMode); err != nil {
		return errs.New(errs.CodeRuntime, fmt.Sprintf("failed to write trust file %s: %v", p, err))
	}
	return nil
}

func evalReal(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func resolvedAbsSet(items []any) map[string]struct{} {
	out := make(map[string]struct{})
	for _, item := range items {
		s, ok := item.(string)
		if !ok || !filepath.IsAbs(s) {
			continue
		}
		out[evalReal(s)] = struct{}{}
	}
	return out
}

func splitCopilotHeader(raw string) string {
	var header strings.Builder
	for line := range strings.SplitAfterSeq(raw, "\n") {
		if copilotCommentRe.MatchString(line) {
			header.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				header.WriteByte('\n')
			}
			continue
		}
		if strings.TrimSpace(line) != "" {
			break
		}
	}
	return header.String()
}

func updateTrustedList(p, key string, folders []string, home string, allowComments, write bool) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	header := ""
	format := "json"
	if allowComments {
		header = splitCopilotHeader(raw)
		format = "jsonc"
	}
	data, err := sync.ParseJSONObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	var trusted []any
	if cur, exists := data.Get(key); exists {
		var ok bool
		trusted, ok = cur.([]any)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": "+key+" must be a JSON array")
		}
	}
	existing := resolvedAbsSet(trusted)
	var changed []string
	for _, f := range folders {
		if _, ok := existing[evalReal(f)]; !ok {
			changed = append(changed, f)
		}
	}
	if len(changed) > 0 && write {
		for _, f := range changed {
			trusted = append(trusted, f)
		}
		data.Set(key, trusted)
		if err := writeTrustText(p, header+sync.FormatJSONObject(data), home, 0, false); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func updatePiTrust(p string, folders []string, home string, write bool) ([]string, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	data, err := sync.ParseJSONObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	for _, k := range data.Keys {
		if _, ok := data.Values[k].(bool); !ok {
			return nil, errs.New(errs.CodeRuntime, p+": trust entries must map paths to booleans")
		}
	}
	var changed []string
	for _, f := range folders {
		if b, ok := data.Values[f].(bool); !ok || !b {
			changed = append(changed, f)
		}
	}
	if len(changed) > 0 && write {
		for _, f := range changed {
			data.Set(f, true)
		}
		if err := writeTrustText(p, sync.FormatSortedJSONObject(data), home, 0o600, true); err != nil {
			return nil, err
		}
	}
	return changed, nil
}

func harnessInstalled(rel, home string) (bool, error) {
	dir := filepath.Dir(filepath.Join(home, rel))
	if err := fsx.RejectSymlinkPath(dir, home, "harness directory"); err != nil {
		return false, err
	}
	info, err := os.Stat(dir)
	return err == nil && info.IsDir(), nil
}

func agyProjectFolders(p, text string) (map[string]struct{}, error) {
	data, err := sync.ParseJSONObject(text, p, "json")
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	pr, exists := data.Get("projectResources")
	if !exists || pr == nil {
		return out, nil
	}
	prObj, ok := pr.(*sync.JSONObject)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
	}
	resVal, hasRes := prObj.Get("resources")
	if !hasRes || resVal == nil {
		return out, nil
	}
	resources, ok := resVal.([]any)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
	}
	for _, entry := range resources {
		obj, ok := entry.(*sync.JSONObject)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": projectResources.resources must be a JSON array of objects")
		}
		uri, _ := obj.Get("folderUri")
		uriStr, _ := uri.(string)
		if uriStr == "" {
			if gf, ok := obj.Get("gitFolder"); ok {
				if gfObj, ok := gf.(*sync.JSONObject); ok {
					u2, _ := gfObj.Get("folderUri")
					uriStr, _ = u2.(string)
				}
			}
		}
		if strings.HasPrefix(uriStr, "file://") {
			if u, err := url.Parse(uriStr); err == nil {
				if rawPath, err := url.PathUnescape(u.Path); err == nil && rawPath != "" {
					out[evalReal(rawPath)] = struct{}{}
				}
			}
		}
	}
	return out, nil
}

func registerAgyProjects(folders, include []string, home string, write bool) ([]string, error) {
	registry := filepath.Join(home, ".gemini", "config", "projects")
	if err := fsx.RejectSymlinkPath(registry, home, "project registry"); err != nil {
		return nil, err
	}
	info, err := os.Stat(registry)
	if err != nil || !info.IsDir() {
		return nil, nil //nolint:nilerr // missing project registry means nothing to update
	}
	entries, err := os.ReadDir(registry)
	if err != nil {
		return nil, err
	}
	listed := make(map[string]struct{})
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(registry, e.Name())
		text, err := readTrustText(p)
		if err != nil {
			return nil, err
		}
		set, err := agyProjectFolders(p, text)
		if err != nil {
			return nil, err
		}
		for k := range set {
			listed[k] = struct{}{}
		}
	}
	patterns := make([]string, len(include))
	for i, pat := range include {
		patterns[i] = evalReal(config.ExpandPath(pat, home))
	}
	chezmoi := evalReal(filepath.Join(home, ".local", "share", "chezmoi"))
	var added []string
	for _, folder := range folders {
		if _, err := os.Stat(filepath.Join(folder, ".git")); err != nil {
			continue
		}
		if _, ok := listed[folder]; ok {
			continue
		}
		matched := false
		for _, pat := range patterns {
			if fullMatch(folder, pat) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		name := folder
		if folder == chezmoi {
			name = "fmind/dot"
		} else if rel, err := filepath.Rel(home, folder); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			name = rel
		}
		slug := strings.Trim(slugSanitizeRe.ReplaceAllString(strings.ToLower(name), "-"), "-.:")
		sum := sha256.Sum256([]byte(folder))
		digest := hex.EncodeToString(sum[:])
		projectID := "local-" + slug
		if slug == "" {
			projectID = "local-" + digest[:24]
		}
		target := filepath.Join(registry, projectID+".json")
		if _, exists, err := fsx.LstatRegular(target, "trust file"); err != nil {
			return nil, err
		} else if exists {
			if slug != "" {
				projectID = "local-" + slug + "-" + digest[:8]
			} else {
				projectID = "local-" + digest[:24]
			}
			target = filepath.Join(registry, projectID+".json")
			if _, exists2, err := fsx.LstatRegular(target, "trust file"); err != nil {
				return nil, err
			} else if exists2 {
				continue
			}
		}
		if write {
			u := url.URL{Scheme: "file", Path: folder}
			resObj := sync.NewJSONObject()
			resObj.Set("folderUri", u.String())
			pr := sync.NewJSONObject()
			pr.Set("resources", []any{resObj})
			payload := sync.NewJSONObject()
			payload.Set("id", projectID)
			payload.Set("name", name)
			payload.Set("projectResources", pr)
			if err := writeTrustText(target, sync.FormatJSONObject(payload), home, 0, false); err != nil {
				return nil, err
			}
		}
		listed[folder] = struct{}{}
		added = append(added, folder)
	}
	return added, nil
}

// GitHubOwner extracts the GitHub owner from a validated HTTPS, SSH, or SCP remote URL.
func GitHubOwner(origin string) (string, bool) {
	cleaned := strings.TrimSpace(origin)
	if cleaned == "" || strings.ContainsAny(cleaned, "?#\\") {
		return "", false
	}
	for _, r := range cleaned {
		if unicode.IsSpace(r) || r < 32 || r == 127 {
			return "", false
		}
	}
	var repoPath string
	if strings.Contains(cleaned, "://") {
		u, err := url.Parse(cleaned)
		if err != nil {
			return "", false
		}
		if u.Scheme != "https" && u.Scheme != "ssh" {
			return "", false
		}
		if strings.ToLower(u.Hostname()) != "github.com" {
			return "", false
		}
		if u.User != nil {
			if u.User.Username() == "" {
				return "", false
			}
			if _, hasPass := u.User.Password(); hasPass {
				return "", false
			}
		}
		defaultPort := "443"
		if u.Scheme == "ssh" {
			defaultPort = "22"
		}
		if port := u.Port(); port != "" && port != defaultPort {
			return "", false
		}
		if !strings.HasPrefix(u.Path, "/") {
			return "", false
		}
		repoPath = u.Path[1:]
	} else {
		m := githubSCPOriginRe.FindStringSubmatch(cleaned)
		if m == nil {
			return "", false
		}
		repoPath = m[1]
	}
	m := githubRepoPathRe.FindStringSubmatch(repoPath)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func allowedOrigin(ctx context.Context, s *state.State, repository string, owners []string) bool {
	res, err := s.Runner.Run(ctx, []string{"git", "remote", "get-url", "origin"}, runner.RunOptions{
		Dir:     repository,
		Timeout: originTimeout,
		Check:   false,
	})
	if err != nil || res.ReturnCode != 0 {
		return false
	}
	owner, ok := GitHubOwner(res.Stdout)
	if !ok {
		return false
	}
	low := strings.ToLower(owner)
	for _, allowed := range owners {
		if strings.ToLower(allowed) == low {
			return true
		}
	}
	return false
}

func forbiddenSet(home string) map[string]struct{} {
	out := map[string]struct{}{home: {}}
	cur := home
	for {
		parent := filepath.Dir(cur)
		out[parent] = struct{}{}
		if parent == cur {
			break
		}
		cur = parent
	}
	return out
}

func targetFolders(ctx context.Context, s *state.State, target, home string, forbidden map[string]struct{}, owners []string) ([]string, []string, error) {
	if target != "all" {
		p := evalReal(config.ExpandPath(target, home))
		info, err := os.Stat(p)
		if err != nil || !info.IsDir() {
			return nil, nil, errs.New(errs.CodeRuntime, p+" is not a directory")
		}
		if _, bad := forbidden[p]; bad {
			return nil, nil, errs.New(errs.CodeRuntime, "refusing to trust "+p+": it contains the home directory")
		}
		repos, err := repo.FindGitRepositories(ctx, s, []string{p})
		if err != nil {
			if _, isNotGit := errors.AsType[*errs.NotGitWorkTreeError](err); isNotGit {
				return []string{p}, nil, nil
			}
			return nil, nil, err
		}
		return repos, nil, nil
	}
	candidates, err := repo.FindGitRepositories(ctx, s, nil)
	if err != nil {
		return nil, nil, err
	}
	allowed, err := runner.RunParallel(ctx, originConcurrency, candidates, func(c context.Context, r string) (bool, error) {
		return allowedOrigin(c, s, r, owners), nil
	})
	if err != nil {
		return nil, nil, err
	}
	var trusted, skipped []string
	for i, r := range candidates {
		if allowed[i] {
			trusted = append(trusted, r)
		} else {
			skipped = append(skipped, r)
		}
	}
	slices.Sort(trusted)
	return trusted, skipped, nil
}

func checkTrustedList(p, key string, folders []string, allowComments bool) (map[string]struct{}, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	format := "json"
	if allowComments {
		format = "jsonc"
	}
	data, err := sync.ParseJSONObject(raw, p, format)
	if err != nil {
		return nil, err
	}
	val, exists := data.Get(key)
	if !exists || val == nil {
		return out, nil
	}
	items, ok := val.([]any)
	if !ok {
		return nil, errs.New(errs.CodeRuntime, p+": "+key+" must be a JSON array")
	}
	trusted := resolvedAbsSet(items)
	for _, f := range folders {
		if _, ok := trusted[f]; ok {
			out[f] = struct{}{}
		}
	}
	return out, nil
}

func checkPiTrust(p string, folders []string) (map[string]struct{}, error) {
	raw, err := readTrustText(p)
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	data, err := sync.ParseJSONObject(raw, p, "json")
	if err != nil {
		return nil, err
	}
	trusted := make(map[string]struct{})
	for _, k := range data.Keys {
		b, ok := data.Values[k].(bool)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, p+": trust entries must map paths to booleans")
		}
		if b && filepath.IsAbs(k) {
			trusted[evalReal(k)] = struct{}{}
		}
	}
	for _, f := range folders {
		if _, ok := trusted[f]; ok {
			out[f] = struct{}{}
		}
	}
	return out, nil
}

// Run registers or verifies folder trust and Antigravity projects across installed harnesses.
func Run(ctx context.Context, s *state.State, opts Options) error {
	targets := opts.Targets
	if len(targets) == 0 {
		targets = []string{"."}
	}
	if opts.Check && opts.DryRun {
		return errs.NewUsage("cannot combine --check with --dry-run")
	}
	if opts.Check && slices.Contains(targets, "all") {
		return errs.NewUsage("cannot combine --check with 'all'")
	}
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	home := evalReal(s.HomeDir())
	forbidden := forbiddenSet(home)
	selected := make(map[string]struct{})
	excluded := make(map[string]struct{})
	for _, t := range targets {
		found, skipped, err := targetFolders(ctx, s, t, home, forbidden, cfg.Trust.GitHubOwners)
		if err != nil {
			return err
		}
		for _, f := range found {
			selected[f] = struct{}{}
		}
		for _, sk := range skipped {
			excluded[sk] = struct{}{}
		}
	}
	folders := make([]string, 0, len(selected))
	for f := range selected {
		if _, bad := forbidden[f]; bad {
			return errs.New(errs.CodeRuntime, "refusing to trust "+f+": it contains the home directory")
		}
		folders = append(folders, f)
	}
	slices.Sort(folders)
	skipped := make([]string, 0)
	for sk := range excluded {
		if _, ok := selected[sk]; !ok {
			skipped = append(skipped, sk)
		}
	}
	slices.Sort(skipped)

	hasAgy, err := harnessInstalled(agySettingsRel, home)
	if err != nil {
		return err
	}
	hasCopilot, err := harnessInstalled(copilotConfigRel, home)
	if err != nil {
		return err
	}
	hasPi, err := harnessInstalled(piTrustRel, home)
	if err != nil {
		return err
	}
	var harnesses []string
	if hasAgy {
		harnesses = append(harnesses, "agy")
	}
	if hasCopilot {
		harnesses = append(harnesses, "copilot")
	}
	if hasPi {
		harnesses = append(harnesses, "pi")
	}
	color := report.UseColor(s.Stdout, s.NoColor)
	if len(harnesses) == 0 {
		if opts.AsJSON {
			if err := report.WriteJSON(s.Stdout, trustJSONReport{
				Schema:    Schema,
				Mode:      modeName(opts),
				Passed:    !opts.Check,
				Harnesses: []string{},
				Folders:   []folderReport{},
				Skipped:   skipped,
			}); err != nil {
				return err
			}
		} else {
			_, _ = io.WriteString(s.Stdout, report.Style("○ No agent harness state found; nothing to trust yet.", "dim", color)+"\n")
		}
		if opts.Check {
			return &errs.SilentExitError{Code: 1}
		}
		return nil
	}

	if opts.Check {
		return runCheck(s, folders, skipped, harnesses, hasAgy, hasCopilot, hasPi, home, opts)
	}
	write := !opts.DryRun
	addedByHarness := make(map[string]map[string]struct{})
	if hasAgy {
		changed, err := updateTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, home, false, write)
		if err != nil {
			return err
		}
		addedByHarness["agy"] = toSet(changed)
	}
	if hasCopilot {
		changed, err := updateTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, home, true, write)
		if err != nil {
			return err
		}
		addedByHarness["copilot"] = toSet(changed)
	}
	if hasPi {
		changed, err := updatePiTrust(filepath.Join(home, piTrustRel), folders, home, write)
		if err != nil {
			return err
		}
		addedByHarness["pi"] = toSet(changed)
	}
	var projects []string
	if hasAgy {
		projects, err = registerAgyProjects(folders, cfg.Trust.AgyProjects, home, write)
		if err != nil {
			return err
		}
	}
	var folderReports []folderReport
	for _, f := range folders {
		var added []string
		for _, h := range harnesses {
			if _, ok := addedByHarness[h][f]; ok {
				added = append(added, h)
			}
		}
		st := "already_trusted"
		if len(added) > 0 {
			st = "trusted"
			if opts.DryRun {
				st = "would_trust"
			}
		}
		folderReports = append(folderReports, folderReport{Path: f, Status: st, Harnesses: added})
	}
	if opts.AsJSON {
		shown := folderReports
		if opts.Quiet {
			shown = make([]folderReport, 0)
			for _, fr := range folderReports {
				if fr.Status != "already_trusted" {
					shown = append(shown, fr)
				}
			}
		}
		return report.WriteJSON(s.Stdout, trustJSONReport{
			Schema:    Schema,
			Mode:      modeName(opts),
			Passed:    true,
			Harnesses: harnesses,
			Folders:   shown,
			Skipped:   skipped,
			Projects:  projects,
		})
	}
	verb := "trusted in "
	if opts.DryRun {
		verb = "would trust in "
	}
	for _, fr := range folderReports {
		if opts.Quiet && fr.Status == "already_trusted" {
			continue
		}
		if len(fr.Harnesses) > 0 {
			_, _ = io.WriteString(s.Stdout, report.Style("+", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": "+verb+strings.Join(fr.Harnesses, ", ")+"\n")
		} else {
			_, _ = io.WriteString(s.Stdout, report.Style("✓", "dim", color)+" "+report.Style(fr.Path, "bold", color)+": "+report.Style("already trusted", "dim", color)+"\n")
		}
	}
	projVerb := "added to agy Remote Control projects"
	if opts.DryRun {
		projVerb = "would add to agy Remote Control projects"
	}
	for _, p := range projects {
		_, _ = io.WriteString(s.Stdout, report.Style("+", "pass", color)+" "+report.Style(p, "bold", color)+": "+projVerb+"\n")
	}
	if !opts.Quiet {
		for _, sk := range skipped {
			_, _ = io.WriteString(s.Stdout, report.Style("-", "warn", color)+" "+sk+": "+report.Style("skipped (origin is not a github.com repository of trust.github_owners)", "dim", color)+"\n")
		}
	}
	return nil
}

func runCheck(s *state.State, folders, skipped, harnesses []string, hasAgy, hasCopilot, hasPi bool, home string, opts Options) error {
	trustedMap := make(map[string]map[string]struct{})
	var err error
	if hasAgy {
		trustedMap["agy"], err = checkTrustedList(filepath.Join(home, agySettingsRel), "trustedWorkspaces", folders, false)
		if err != nil {
			return err
		}
	}
	if hasCopilot {
		trustedMap["copilot"], err = checkTrustedList(filepath.Join(home, copilotConfigRel), "trustedFolders", folders, true)
		if err != nil {
			return err
		}
	}
	if hasPi {
		trustedMap["pi"], err = checkPiTrust(filepath.Join(home, piTrustRel), folders)
		if err != nil {
			return err
		}
	}
	allOK := true
	folderReports := make([]folderReport, 0, len(folders))
	for _, f := range folders {
		var missing []string
		for _, h := range harnesses {
			if _, ok := trustedMap[h][f]; !ok {
				missing = append(missing, h)
			}
		}
		if len(missing) > 0 {
			allOK = false
			folderReports = append(folderReports, folderReport{Path: f, Status: "missing", Missing: missing})
		} else {
			folderReports = append(folderReports, folderReport{Path: f, Status: "trusted", Harnesses: harnesses})
		}
	}
	shown := folderReports
	if opts.Quiet {
		shown = make([]folderReport, 0)
		for _, fr := range folderReports {
			if fr.Status == "missing" {
				shown = append(shown, fr)
			}
		}
	}
	if opts.AsJSON {
		if err := report.WriteJSON(s.Stdout, trustJSONReport{
			Schema:    Schema,
			Mode:      "check",
			Passed:    allOK,
			Harnesses: harnesses,
			Folders:   shown,
			Skipped:   skipped,
		}); err != nil {
			return err
		}
	} else {
		color := report.UseColor(s.Stdout, s.NoColor)
		for _, fr := range shown {
			if fr.Status == "missing" {
				_, _ = io.WriteString(s.Stdout, report.Style("-", "warn", color)+" "+report.Style(fr.Path, "bold", color)+": not trusted in "+strings.Join(fr.Missing, ", ")+"\n")
			} else {
				_, _ = io.WriteString(s.Stdout, report.Style("✓", "pass", color)+" "+report.Style(fr.Path, "bold", color)+": trusted in "+strings.Join(harnesses, ", ")+"\n")
			}
		}
	}
	if !allOK {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

func modeName(opts Options) string {
	if opts.Check {
		return "check"
	}
	if opts.DryRun {
		return "dry_run"
	}
	return "apply"
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, i := range items {
		out[i] = struct{}{}
	}
	return out
}
