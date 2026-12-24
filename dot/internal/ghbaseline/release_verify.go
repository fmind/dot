package ghbaseline

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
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

	"golang.org/x/sync/errgroup"

	dotcli "github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
)

var commitSHARE = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ReleaseVerifyOptions configures `dot tool github verify-release`.
type ReleaseVerifyOptions struct {
	Repository string
	Tag        string
	SHA        string
	Workflow   string
	SkipAssets bool
	AsJSON     bool
	Quiet      bool
}

// ReleaseCheck records one named release verification assertion.
type ReleaseCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// WorkflowSummary summarizes the latest run of one workflow event on the release commit.
type WorkflowSummary struct {
	Name       string `json:"name"`
	Path       string `json:"path,omitempty"`
	Attempt    int    `json:"attempt"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Event      string `json:"event"`
	URL        string `json:"url"`
}

// AssetSummary records verification state for one downloaded release asset.
type AssetSummary struct {
	Name     string `json:"name"`
	Checksum string `json:"checksum"`
	Verified bool   `json:"verified"`
}

// ReleaseReport is the structured output of `dot tool github verify-release`.
type ReleaseReport struct {
	Repository   string            `json:"repository"`
	Tag          string            `json:"tag"`
	TagObjectSHA string            `json:"tag_object_sha,omitempty"`
	CommitSHA    string            `json:"commit_sha"`
	ReleaseURL   string            `json:"release_url,omitempty"`
	Immutable    bool              `json:"immutable"`
	ProofRung    string            `json:"proof_rung"`
	Passed       bool              `json:"passed"`
	Checks       []ReleaseCheck    `json:"checks"`
	Workflows    []WorkflowSummary `json:"workflows"`
	Assets       []AssetSummary    `json:"assets"`
}

type ghRefPayload struct {
	Object struct {
		Type string `json:"type"`
		SHA  string `json:"sha"`
	} `json:"object"`
}

type ghReleasePayload struct {
	TagName         string `json:"tagName"`
	Name            string `json:"name"`
	IsDraft         bool   `json:"isDraft"`
	IsPrerelease    bool   `json:"isPrerelease"`
	IsImmutable     bool   `json:"isImmutable"`
	PublishedAt     string `json:"publishedAt"`
	TargetCommitish string `json:"targetCommitish"`
	URL             string `json:"url"`
	Assets          []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"assets"`
}

const (
	maxReleaseAssets    = 64
	maxReleaseBytes     = 512 << 20
	maxChecksumsFileLen = 1 << 20
)

type ghActionsRunsResponse struct {
	TotalCount   int            `json:"total_count"`
	WorkflowRuns []ghRunPayload `json:"workflow_runs"`
}

type ghRunPayload struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	RunAttempt int    `json:"run_attempt"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Event      string `json:"event"`
	HTMLURL    string `json:"html_url"`
}

func hasInvalidTagChar(tag string) bool {
	if strings.Contains(tag, "..") {
		return true
	}
	for i := range len(tag) {
		b := tag[i]
		if b <= 0x20 || b == 0x7f || b == '?' || b == '#' || b == '%' {
			return true
		}
	}
	return false
}

func escapeTagPath(tag string) string {
	parts := strings.Split(tag, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func normalizeWorkflowPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ".github/workflows/cd.yml"
	}
	return strings.TrimPrefix(trimmed, "./")
}

func isNotFoundDiagnostic(res runner.CommandResult) bool {
	combined := strings.ToLower(res.Stderr + "\n" + res.Stdout)
	return strings.Contains(combined, "http 404") ||
		strings.Contains(combined, "not found") ||
		strings.Contains(combined, "release not found")
}

func ghFailureDetail(res runner.CommandResult, fallback string) string {
	if d := runner.DiagnosticLine(res.Stderr, 160); d != "" {
		return fallback + ": " + d
	}
	if d := runner.DiagnosticLine(res.Stdout, 160); d != "" {
		return fallback + ": " + d
	}
	return fmt.Sprintf("%s (exit %d)", fallback, res.ReturnCode)
}

func validateReleaseVerifyOptions(opts ReleaseVerifyOptions) (ReleaseVerifyOptions, error) {
	_, slug, _ := strings.Cut(opts.Repository, "/")
	if !repoRE.MatchString(opts.Repository) || slug == "." || slug == ".." {
		return opts, errs.NewUsage(fmt.Sprintf("expected OWNER/REPO, got %q", opts.Repository))
	}
	opts.Tag = strings.TrimSpace(opts.Tag)
	if opts.Tag == "" || strings.HasPrefix(opts.Tag, "-") || hasInvalidTagChar(opts.Tag) {
		return opts, errs.NewUsage(fmt.Sprintf("invalid TAG: %q", opts.Tag))
	}
	opts.SHA = strings.TrimSpace(opts.SHA)
	if opts.SHA != "" && !commitSHARE.MatchString(opts.SHA) {
		return opts, errs.NewUsage("--sha must be a 40-character lowercase hex commit SHA")
	}
	opts.Workflow = normalizeWorkflowPath(opts.Workflow)
	return opts, nil
}

func runGH(ctx context.Context, r runner.Runner, args []string, timeout time.Duration) (runner.CommandResult, error) {
	return r.Run(ctx, append([]string{"gh"}, args...), runner.RunOptions{Timeout: timeout, Check: false})
}

func resolveTagCommit(ctx context.Context, r runner.Runner, repo, tag string) (tagObjSHA, commitSHA string, err error) {
	res, err := runGH(ctx, r, []string{"api", "repos/" + repo + "/git/ref/tags/" + escapeTagPath(tag)}, 30*time.Second)
	if err != nil {
		return "", "", err
	}
	if res.ReturnCode != 0 {
		if isNotFoundDiagnostic(res) {
			return "", "", errs.NewNotFound(fmt.Sprintf("tag %s not found in %s", tag, repo), "Verify the tag exists on origin.")
		}
		return "", "", fmt.Errorf("%s", ghFailureDetail(res, fmt.Sprintf("resolve tag %s in %s failed", tag, repo)))
	}
	var ref ghRefPayload
	if err := json.Unmarshal([]byte(res.Stdout), &ref); err != nil {
		return "", "", fmt.Errorf("parse tag ref JSON: %w", err)
	}
	if ref.Object.Type == "commit" && commitSHARE.MatchString(ref.Object.SHA) {
		return "", ref.Object.SHA, nil
	}
	if ref.Object.Type == "tag" && commitSHARE.MatchString(ref.Object.SHA) {
		tagObjSHA = ref.Object.SHA
		tres, err := runGH(ctx, r, []string{"api", "repos/" + repo + "/git/tags/" + tagObjSHA}, 30*time.Second)
		if err != nil {
			return tagObjSHA, "", err
		}
		if tres.ReturnCode != 0 {
			return tagObjSHA, "", fmt.Errorf("%s", ghFailureDetail(tres, "dereference annotated tag "+tag+" failed"))
		}
		var peeled ghRefPayload
		if err := json.Unmarshal([]byte(tres.Stdout), &peeled); err != nil {
			return tagObjSHA, "", fmt.Errorf("parse tag object JSON: %w", err)
		}
		if !commitSHARE.MatchString(peeled.Object.SHA) {
			return tagObjSHA, "", fmt.Errorf("tag %s did not peel to a commit SHA", tag)
		}
		return tagObjSHA, peeled.Object.SHA, nil
	}
	return "", "", fmt.Errorf("unexpected tag object type %q for %s", ref.Object.Type, tag)
}

func summarizeWorkflows(runs []ghRunPayload, wantWorkflow string) (summaries []WorkflowSummary, allGreen, signerOK bool) {
	type runKey struct {
		workflow string
		event    string
	}
	latest := make(map[runKey]ghRunPayload)
	for _, r := range runs {
		normPath := strings.TrimPrefix(strings.TrimSpace(r.Path), "./")
		wfKey := normPath
		if wfKey == "" {
			wfKey = r.Name
		}
		key := runKey{workflow: wfKey, event: r.Event}
		cur, exists := latest[key]
		if !exists || r.ID > cur.ID || (r.ID == cur.ID && r.RunAttempt >= cur.RunAttempt) {
			latest[key] = r
		}
	}
	keys := make([]runKey, 0, len(latest))
	for k := range latest {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b runKey) int {
		if c := strings.Compare(a.workflow, b.workflow); c != 0 {
			return c
		}
		return strings.Compare(a.event, b.event)
	})
	out := make([]WorkflowSummary, 0, len(keys))
	allGreen = len(keys) > 0
	wantNorm := normalizeWorkflowPath(wantWorkflow)
	for _, k := range keys {
		r := latest[k]
		normPath := strings.TrimPrefix(strings.TrimSpace(r.Path), "./")
		out = append(out, WorkflowSummary{
			Name:       r.Name,
			Path:       normPath,
			Attempt:    r.RunAttempt,
			Status:     r.Status,
			Conclusion: r.Conclusion,
			Event:      r.Event,
			URL:        r.HTMLURL,
		})
		if r.Status != "completed" || (r.Conclusion != "success" && r.Conclusion != "skipped") {
			allGreen = false
		}
		if normPath == wantNorm && r.Status == "completed" && r.Conclusion == "success" {
			signerOK = true
		}
	}
	return out, allGreen, signerOK
}

func sha256File(path string) (string, error) {
	f, err := fsx.OpenRegularNoFollow(path, "release asset")
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyChecksumsFile(dir string, expectedAssets []string) ([]AssetSummary, error) {
	chkPath := filepath.Join(dir, "checksums.txt")
	f, err := fsx.OpenRegularNoFollow(chkPath, "checksums.txt")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxChecksumsFileLen+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxChecksumsFileLen {
		return nil, errors.New("checksums.txt exceeds size limit")
	}
	var out []AssetSummary
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if len(out) >= maxReleaseAssets {
			return nil, errors.New("checksums.txt exceeds asset count limit")
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("malformed checksum line: %q", line)
		}
		want := strings.ToLower(fields[0])
		name := filepath.Base(strings.TrimPrefix(fields[1], "*"))
		if seen[name] {
			return nil, fmt.Errorf("duplicate checksum entry: %s", name)
		}
		seen[name] = true
		got, err := sha256File(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("checksum %s: %w", name, err)
		}
		out = append(out, AssetSummary{
			Name:     name,
			Checksum: got,
			Verified: got == want,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for _, assetName := range expectedAssets {
		if assetName != "checksums.txt" && !seen[filepath.Base(assetName)] {
			return nil, fmt.Errorf("checksums.txt missing entry for asset: %s", assetName)
		}
	}
	return out, nil
}

func addCheck(rep *ReleaseReport, name, status, detail string) {
	rep.Checks = append(rep.Checks, ReleaseCheck{Name: name, Status: status, Detail: detail})
	if status == "fail" {
		rep.Passed = false
	}
}

func verifyAssetAttestations(ctx context.Context, r runner.Runner, dir string, assets []AssetSummary, opts ReleaseVerifyOptions, commitSHA string, rep *ReleaseReport) error {
	signer := opts.Repository + "/" + opts.Workflow
	for _, a := range assets {
		assetPath := filepath.Join(dir, a.Name)
		res, err := runGH(ctx, r, []string{
			"attestation", "verify", assetPath,
			"--repo", opts.Repository,
			"--signer-workflow", signer,
			"--source-digest", commitSHA,
		}, 60*time.Second)
		if err != nil {
			if cerr := runner.CanceledErr(ctx, err); cerr != nil {
				return cerr
			}
			addCheck(rep, "asset-attestations", "fail", fmt.Sprintf("gh attestation verify %s failed: %s", a.Name, err.Error()))
			return nil
		}
		if res.ReturnCode != 0 {
			addCheck(rep, "asset-attestations", "fail", ghFailureDetail(res, "gh attestation verify "+a.Name+" failed"))
			return nil
		}
	}
	addCheck(rep, "asset-attestations", "pass", fmt.Sprintf("%d asset attestation(s) verified", len(assets)))
	return nil
}

func checkReleaseAssetLimits(rel ghReleasePayload, rep *ReleaseReport) ([]string, bool) {
	if len(rel.Assets) > maxReleaseAssets {
		addCheck(rep, "assets-download", "fail", fmt.Sprintf("release has %d assets (limit %d)", len(rel.Assets), maxReleaseAssets))
		return nil, false
	}
	var totalBytes int64
	expectedNames := make([]string, 0, len(rel.Assets))
	for _, a := range rel.Assets {
		if a.Size < 0 {
			addCheck(rep, "assets-download", "fail", fmt.Sprintf("release asset %s has negative size", a.Name))
			return nil, false
		}
		totalBytes += a.Size
		if totalBytes > maxReleaseBytes {
			addCheck(rep, "assets-download", "fail", fmt.Sprintf("release assets exceed %d MiB download limit", maxReleaseBytes>>20))
			return nil, false
		}
		expectedNames = append(expectedNames, a.Name)
	}
	return expectedNames, true
}

func verifyReleaseAssets(ctx context.Context, r runner.Runner, opts ReleaseVerifyOptions, rel ghReleasePayload, rep *ReleaseReport) error {
	expectedNames, ok := checkReleaseAssetLimits(rel, rep)
	if !ok {
		return nil
	}
	tmp, err := os.MkdirTemp("", "dot-release-verify-*")
	if err != nil {
		addCheck(rep, "assets", "fail", "cannot create temp dir: "+err.Error())
		return nil
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := os.Chmod(tmp, 0o700); err != nil { //nolint:gosec // G302: temp dir requires owner execute bit
		addCheck(rep, "assets", "fail", "cannot secure temp dir: "+err.Error())
		return nil
	}
	dl, err := runGH(ctx, r, []string{"release", "download", opts.Tag, "-R", opts.Repository, "--dir", tmp}, 120*time.Second)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		addCheck(rep, "assets-download", "fail", "gh release download failed: "+err.Error())
		return nil
	}
	if dl.ReturnCode != 0 {
		addCheck(rep, "assets-download", "fail", ghFailureDetail(dl, "gh release download failed"))
		return nil
	}
	addCheck(rep, "assets-download", "pass", "downloaded to isolated temp dir")

	vr, err := runGH(ctx, r, []string{"release", "verify", opts.Tag, "-R", opts.Repository}, 60*time.Second)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		addCheck(rep, "release-attestation", "fail", "gh release verify failed: "+err.Error())
	} else if vr.ReturnCode != 0 {
		addCheck(rep, "release-attestation", "fail", ghFailureDetail(vr, "gh release verify failed"))
	} else {
		addCheck(rep, "release-attestation", "pass", "gh release verify passed")
	}

	chkPath := filepath.Join(tmp, "checksums.txt")
	if _, statErr := os.Stat(chkPath); statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			addCheck(rep, "checksums", "fail", "missing checksums.txt asset")
		} else {
			addCheck(rep, "checksums", "fail", "cannot inspect checksums.txt: "+statErr.Error())
		}
		return nil
	}
	assets, chkErr := verifyChecksumsFile(tmp, expectedNames)
	if chkErr != nil {
		addCheck(rep, "checksums", "fail", chkErr.Error())
		return nil
	}
	rep.Assets = assets
	allOK := len(assets) > 0
	for _, a := range assets {
		if !a.Verified {
			allOK = false
		}
	}
	if !allOK {
		addCheck(rep, "checksums", "fail", "checksum mismatch detected")
		return nil
	}
	va, err := runGH(ctx, r, []string{"release", "verify-asset", opts.Tag, chkPath, "-R", opts.Repository}, 60*time.Second)
	if err != nil {
		if cerr := runner.CanceledErr(ctx, err); cerr != nil {
			return cerr
		}
		addCheck(rep, "checksums", "fail", "gh release verify-asset checksums.txt failed: "+err.Error())
		return nil
	}
	if va.ReturnCode != 0 {
		addCheck(rep, "checksums", "fail", ghFailureDetail(va, "gh release verify-asset checksums.txt failed"))
		return nil
	}
	addCheck(rep, "checksums", "pass", fmt.Sprintf("%d asset checksums verified", len(assets)))
	return verifyAssetAttestations(ctx, r, tmp, assets, opts, rep.CommitSHA, rep)
}

func fetchReleaseAndRuns(ctx context.Context, r runner.Runner, repo, tag, commitSHA string) (rel ghReleasePayload, runs []ghRunPayload, err error) {
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		res, rerr := runGH(gctx, r, []string{
			"release", "view", tag, "-R", repo,
			"--json", "tagName,name,isDraft,isPrerelease,isImmutable,publishedAt,targetCommitish,assets,url",
		}, 30*time.Second)
		if rerr != nil {
			return rerr
		}
		if res.ReturnCode != 0 {
			if isNotFoundDiagnostic(res) {
				return errs.NewNotFound(fmt.Sprintf("release %s not found in %s", tag, repo), "Verify the GitHub Release is published.")
			}
			return fmt.Errorf("%s", ghFailureDetail(res, fmt.Sprintf("gh release view %s failed", tag)))
		}
		return json.Unmarshal([]byte(res.Stdout), &rel)
	})
	g.Go(func() error {
		res, rerr := runGH(gctx, r, []string{
			"api", "--paginate", "--slurp", "repos/" + repo + "/actions/runs?head_sha=" + commitSHA + "&per_page=100",
		}, 30*time.Second)
		if rerr != nil {
			return rerr
		}
		if res.ReturnCode != 0 {
			return fmt.Errorf("%s", ghFailureDetail(res, "gh api actions/runs failed"))
		}
		parsed, perr := parseActionsRunsPages([]byte(res.Stdout))
		if perr != nil {
			return perr
		}
		runs = parsed
		return nil
	})
	err = g.Wait()
	return rel, runs, err
}

func parseActionsRunsPages(raw []byte) ([]ghRunPayload, error) {
	trimmed := strings.TrimSpace(string(raw))
	var pages []ghActionsRunsResponse
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &pages); err != nil {
			return nil, fmt.Errorf("parse actions/runs JSON pages: %w", err)
		}
	} else {
		var single ghActionsRunsResponse
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, fmt.Errorf("parse actions/runs JSON: %w", err)
		}
		pages = []ghActionsRunsResponse{single}
	}
	var all []ghRunPayload
	total := 0
	for _, p := range pages {
		if p.TotalCount > total {
			total = p.TotalCount
		}
		all = append(all, p.WorkflowRuns...)
	}
	if total > 0 && len(all) < total {
		return nil, fmt.Errorf("incomplete actions/runs pagination: got %d of %d runs", len(all), total)
	}
	return all, nil
}

func writeReleaseText(st *dotcli.State, rep ReleaseReport, quiet bool) error {
	rows := make([][]string, 0, len(rep.Checks))
	for _, c := range rep.Checks {
		if quiet && c.Status == "pass" {
			continue
		}
		rows = append(rows, []string{c.Name, strings.ToUpper(c.Status), c.Detail})
	}
	if len(rows) > 0 {
		if err := report.WriteTable(st.Stdout, []string{"CHECK", "STATUS", "DETAIL"}, rows, report.TableOptions{
			NoColor: st.NoColor,
			CellStyle: func(_, col int, cell string) string {
				if col == 0 {
					return "bold"
				}
				if col == 1 {
					return strings.ToLower(cell)
				}
				return ""
			},
		}); err != nil {
			return err
		}
	}
	verdict := "PASS"
	if !rep.Passed {
		verdict = "FAIL"
	}
	badge := report.Style(verdict, strings.ToLower(verdict), report.UseColor(st.Stdout, st.NoColor))
	_, err := fmt.Fprintf(st.Stdout, "%s %s %s (%s, proof: %s)\n", badge, rep.Repository, rep.Tag, rep.CommitSHA[:min(12, len(rep.CommitSHA))], rep.ProofRung)
	return err
}

func evaluateReleaseMetadata(rep *ReleaseReport, rel ghReleasePayload, wantTag string) {
	rep.ReleaseURL = rel.URL
	rep.Immutable = rel.IsImmutable
	switch {
	case rel.TagName != wantTag:
		addCheck(rep, "release", "fail", fmt.Sprintf("tagName %q != %q", rel.TagName, wantTag))
	case rel.IsDraft:
		addCheck(rep, "release", "fail", "release is still a draft")
	default:
		status, detail := "pass", "published"
		if !rel.IsImmutable {
			status = "warn"
			detail = "published (not immutable)"
		}
		addCheck(rep, "release", status, detail)
	}
}

func emitReleaseReport(st *dotcli.State, rep ReleaseReport, asJSON, quiet bool) error {
	if !asJSON {
		return writeReleaseText(st, rep, quiet)
	}
	if quiet {
		filtered := make([]ReleaseCheck, 0, len(rep.Checks))
		for _, c := range rep.Checks {
			if c.Status != "pass" {
				filtered = append(filtered, c)
			}
		}
		rep.Checks = filtered
	}
	return report.WriteJSON(st.Stdout, rep)
}

// RunVerifyRelease performs a read-only post-publication audit of a GitHub release tag, commit CI, and optional assets.
func RunVerifyRelease(ctx context.Context, st *dotcli.State, opts ReleaseVerifyOptions) error {
	opts, err := validateReleaseVerifyOptions(opts)
	if err != nil {
		return err
	}
	if err := st.RequireTools([][]string{{"gh"}}); err != nil {
		return err
	}
	tagObjSHA, commitSHA, err := resolveTagCommit(ctx, st.Runner, opts.Repository, opts.Tag)
	if err != nil {
		return err
	}
	rep := ReleaseReport{
		Repository:   opts.Repository,
		Tag:          opts.Tag,
		TagObjectSHA: tagObjSHA,
		CommitSHA:    commitSHA,
		Passed:       true,
		ProofRung:    "source-ready",
		Checks:       []ReleaseCheck{},
		Workflows:    []WorkflowSummary{},
		Assets:       []AssetSummary{},
	}
	if opts.SHA != "" && opts.SHA != commitSHA {
		addCheck(&rep, "peeled-tag", "fail", fmt.Sprintf("expected %s, got %s", opts.SHA, commitSHA))
	} else {
		addCheck(&rep, "peeled-tag", "pass", commitSHA)
	}
	rel, runs, err := fetchReleaseAndRuns(ctx, st.Runner, opts.Repository, opts.Tag, commitSHA)
	if err != nil {
		return err
	}
	evaluateReleaseMetadata(&rep, rel, opts.Tag)
	workflows, allGreen, signerOK := summarizeWorkflows(runs, opts.Workflow)
	rep.Workflows = workflows
	if allGreen {
		addCheck(&rep, "ci-workflows", "pass", fmt.Sprintf("%d workflow(s) green on %s", len(workflows), commitSHA[:12]))
		rep.ProofRung = "exact-head-CI"
	} else {
		addCheck(&rep, "ci-workflows", "fail", fmt.Sprintf("%d workflow(s) missing or non-green on %s", len(workflows), commitSHA[:12]))
	}
	if signerOK {
		addCheck(&rep, "signer-workflow", "pass", opts.Workflow+" succeeded on "+commitSHA[:12])
	} else {
		addCheck(&rep, "signer-workflow", "fail", opts.Workflow+" did not succeed on "+commitSHA[:12])
	}
	if !opts.SkipAssets && len(rel.Assets) > 0 {
		if err := verifyReleaseAssets(ctx, st.Runner, opts, rel, &rep); err != nil {
			return err
		}
	} else if opts.SkipAssets {
		addCheck(&rep, "assets", "skip", "skipped by --skip-assets")
	} else {
		addCheck(&rep, "assets", "skip", "no release assets attached")
	}
	if rep.Passed && !rel.IsDraft && (!opts.SkipAssets || len(rel.Assets) == 0) {
		rep.ProofRung = "release-published"
	}
	if err := emitReleaseReport(st, rep, opts.AsJSON, opts.Quiet); err != nil {
		return err
	}
	if !rep.Passed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
