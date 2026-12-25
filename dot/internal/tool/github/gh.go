package github

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/runner"
)

const (
	ghTimeout = 120 * time.Second
)

var (
	errNotFound  = errors.New("http 404")
	errForbidden = errors.New("http 403 plan gated")

	defaultBranchRules = []string{"deletion", "non_fast_forward", "required_linear_history"}
	planGated403       = []string{
		"upgrade to github ",
		"make this repository public to enable this feature",
		"not available on your current plan",
	}
)

type apiError struct {
	kind error
	msg  string
}

func (e *apiError) Error() string { return e.msg }
func (e *apiError) Unwrap() error { return e.kind }

type client struct {
	r      runner.Runner
	stderr io.Writer
	mu     sync.Mutex
}

func newClient(r runner.Runner, stderr io.Writer) *client {
	return &client{r: r, stderr: stderr}
}

func (c *client) logLine(line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, _ = io.WriteString(c.stderr, line+"\n")
}

func formatShellArg(a string) string {
	if a == "" {
		return "''"
	}
	safe := true
	for i := range len(a) {
		ch := a[i]
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') &&
			!strings.ContainsRune("@%_+=:,./-", rune(ch)) {
			safe = false
			break
		}
	}
	if safe {
		return a
	}
	return "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
}

func formatCommand(args []string) string {
	parts := make([]string, len(args)+1)
	parts[0] = "gh"
	for i, a := range args {
		parts[i+1] = formatShellArg(a)
	}
	return strings.Join(parts, " ")
}

func (c *client) gh(ctx context.Context, body any, args ...string) (string, error) {
	ghBin, ok := c.r.Which("gh")
	if !ok {
		return "", errors.New("gh is not on PATH; install it and run `gh auth login`")
	}
	var input string
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		input = string(b)
	}
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, ghBin)
	argv = append(argv, args...)
	res, err := c.r.Run(ctx, argv, runner.RunOptions{
		Input:   input,
		Env:     map[string]string{"GH_PROMPT_DISABLED": "1"},
		Timeout: ghTimeout,
		Check:   false,
	})
	shown := formatCommand(args)
	if err != nil {
		_, isTimeout := errors.AsType[*errs.TimeoutError](err)
		if isTimeout || errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("%s: timed out after %d s: %w", shown, int(ghTimeout.Seconds()), err)
		}
		return "", fmt.Errorf("%s: failed to execute gh (%w)", shown, err)
	}
	if res.ReturnCode != 0 {
		rawDetail := res.Stderr
		if strings.TrimSpace(rawDetail) == "" {
			rawDetail = res.Stdout
		}
		detail := runner.DiagnosticTail(rawDetail, 300)
		if detail == "" {
			detail = fmt.Sprintf("exit status %d", res.ReturnCode)
		}
		lowErr := strings.ToLower(res.Stderr)
		if strings.Contains(res.Stderr, "(HTTP 403)") && slices.ContainsFunc(planGated403, func(m string) bool {
			return strings.Contains(lowErr, m)
		}) {
			return "", &apiError{kind: errForbidden, msg: shown + ": " + detail}
		}
		if strings.Contains(res.Stderr, "(HTTP 404)") {
			return "", &apiError{kind: errNotFound, msg: shown + ": " + detail}
		}
		return "", errors.New(shown + ": " + detail)
	}
	return res.Stdout, nil
}

func (c *client) apiGet(ctx context.Context, path string, paginate bool, key string) (jsontext.Value, error) {
	args := []string{"api", "--method", "GET"}
	if paginate {
		args = append(args, "--paginate", "--slurp")
	}
	args = append(args, path)
	out, err := c.gh(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	raw := jsontext.Value(strings.TrimSpace(out))
	if !raw.IsValid() {
		return nil, fmt.Errorf("GET %s: gh returned invalid JSON", path)
	}
	if !paginate {
		return raw, nil
	}
	var pages []jsontext.Value
	if err := json.Unmarshal(raw, &pages); err != nil {
		return nil, fmt.Errorf("%s: expected a JSON array of pages", path)
	}
	var combined []jsontext.Value
	for _, page := range pages {
		if key != "" {
			rec, err := decodeRecord(page, path)
			if err != nil {
				return nil, err
			}
			rawList := rec[key]
			if len(rawList) == 0 || isJSONNull(rawList) {
				continue
			}
			items, err := decodeSlice(rawList, path)
			if err != nil {
				return nil, err
			}
			combined = append(combined, items...)
			continue
		}
		items, err := decodeSlice(page, path)
		if err != nil {
			return nil, err
		}
		combined = append(combined, items...)
	}
	b, err := json.Marshal(combined)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(b), nil
}

func (c *client) enabled(ctx context.Context, path string, noContent bool) (bool, error) {
	if noContent {
		_, err := c.gh(ctx, nil, "api", "--method", "GET", path)
		if err != nil {
			if errors.Is(err, errNotFound) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
	raw, err := c.apiGet(ctx, path, false, "")
	if err != nil {
		if errors.Is(err, errNotFound) {
			return false, nil
		}
		return false, err
	}
	rec, err := decodeRecord(raw, path)
	if err != nil {
		return false, err
	}
	b, ok := decodeBool(rec["enabled"])
	return ok && b, nil
}

func (c *client) write(ctx context.Context, method, path string, body record) error {
	c.logLine(method + " " + path)
	args := []string{"api", "--method", method}
	var payload any
	if body != nil {
		args = append(args, "--input", "-")
		payload = body
	}
	args = append(args, path)
	_, err := c.gh(ctx, payload, args...)
	return err
}

func redactSecretValue(text, value string) string {
	if value == "" {
		return text
	}
	text = strings.ReplaceAll(text, value, "[REDACTED]")
	if trimmed := strings.TrimSpace(value); trimmed != "" && trimmed != value {
		text = strings.ReplaceAll(text, trimmed, "[REDACTED]")
	}
	if strings.ContainsAny(value, "\r\n") {
		for line := range strings.SplitSeq(value, "\n") {
			line = strings.TrimSpace(line)
			if len(line) >= 8 {
				text = strings.ReplaceAll(text, line, "[REDACTED]")
			}
		}
	}
	return text
}

func (c *client) setEnvSecret(ctx context.Context, repository, envName, name, value string) error {
	ghBin, ok := c.r.Which("gh")
	if !ok {
		return errors.New("gh is not on PATH; install it and run `gh auth login`")
	}
	args := []string{"secret", "set", name, "--repo", repository, "--env", envName}
	shown := formatCommand(args)
	c.logLine(shown)
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, ghBin)
	argv = append(argv, args...)
	res, err := c.r.Run(ctx, argv, runner.RunOptions{
		Input:   value,
		Env:     map[string]string{"GH_PROMPT_DISABLED": "1"},
		Timeout: ghTimeout,
		Check:   false,
	})
	if err != nil {
		_, isTimeout := errors.AsType[*errs.TimeoutError](err)
		if isTimeout || errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("%s: timed out after %d s: %w", shown, int(ghTimeout.Seconds()), err)
		}
		return fmt.Errorf("%s: failed to execute gh (%w)", shown, err)
	}
	if res.ReturnCode != 0 {
		rawDetail := res.Stderr
		if strings.TrimSpace(rawDetail) == "" {
			rawDetail = res.Stdout
		}
		// Redact before truncating so secrets crossing the tail boundary cannot leak a suffix.
		detail := runner.DiagnosticTail(redactSecretValue(rawDetail, value), 300)
		if detail == "" {
			detail = fmt.Sprintf("exit status %d", res.ReturnCode)
		}
		return errors.New(shown + ": " + detail)
	}
	return nil
}

func (c *client) deploymentPolicies(ctx context.Context, base, envName string) (matched bool, others []rawRecord, err error) {
	encoded := url.PathEscape(envName)
	raw, err := c.apiGet(ctx, base+"/environments/"+encoded+"/deployment-branch-policies?per_page=100", true, "branch_policies")
	if err != nil {
		return false, nil, err
	}
	items, err := decodeRecords(raw, base+"/environments/"+encoded)
	if err != nil {
		return false, nil, err
	}
	for _, item := range items {
		t, _ := decodeString(item["type"])
		n, _ := decodeString(item["name"])
		if t == "tag" && n == releaseTags {
			matched = true
		} else {
			others = append(others, item)
		}
	}
	return matched, others, nil
}

func rulesetID(item rawRecord, base string) (int64, error) {
	id, ok := decodeStrictInt(item["id"])
	if !ok {
		return 0, fmt.Errorf("%s/rulesets: unexpected ruleset id", base)
	}
	return id, nil
}

func hasCompleteRulesetDetail(item rawRecord) bool {
	conds, ok := decodeRecordOpt(item["conditions"])
	if !ok {
		return false
	}
	refName, ok := decodeRecordOpt(conds["ref_name"])
	if !ok {
		return false
	}
	_, hasInc := decodeSliceOpt(refName["include"])
	_, hasRules := decodeSliceOpt(item["rules"])
	return hasInc && hasRules
}

func (c *client) rulesetDetail(ctx context.Context, base string, item rawRecord) (rawRecord, error) {
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	id, err := rulesetID(item, base)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("%s/rulesets/%d?includes_parents=true", base, id)
	raw, err := c.apiGet(ctx, path, false, "")
	if err != nil {
		return nil, err
	}
	return decodeRecord(raw, path)
}

func (c *client) tagRulesetCoversReleases(ctx context.Context, base string, item rawRecord, cache map[int64]rawRecord) (bool, error) {
	enf, _ := decodeString(item["enforcement"])
	tgt, _ := decodeString(item["target"])
	if enf != "active" || tgt != "tag" {
		return false, nil
	}
	id, err := rulesetID(item, base)
	if err != nil {
		return false, err
	}
	detail, ok := cache[id]
	if !ok {
		detail, err = c.rulesetDetail(ctx, base, item)
		if err != nil {
			return false, err
		}
		cache[id] = detail
	}
	conds, ok := decodeRecordOpt(detail["conditions"])
	if !ok {
		return false, nil
	}
	refName, ok := decodeRecordOpt(conds["ref_name"])
	if !ok {
		return false, nil
	}
	incRaw, ok := decodeSliceOpt(refName["include"])
	if !ok {
		return false, nil
	}
	hasPattern := false
	for _, entry := range incRaw {
		if s, okS := decodeString(entry); okS && (s == "refs/tags/v*" || s == "~ALL") {
			hasPattern = true
			break
		}
	}
	if !hasPattern {
		return false, nil
	}
	if !excludeIsEmpty(refName["exclude"]) {
		return false, nil
	}
	rulesRaw, ok := decodeSliceOpt(detail["rules"])
	if !ok {
		return false, nil
	}
	var hasDel, hasUpd bool
	for _, r := range rulesRaw {
		rec, okR := decodeRecordOpt(r)
		if !okR {
			continue
		}
		rt, _ := decodeString(rec["type"])
		if rt == "deletion" {
			hasDel = true
		}
		if rt == "update" {
			hasUpd = true
		}
	}
	return hasDel && hasUpd, nil
}

func excludeIsEmpty(excRaw jsontext.Value) bool {
	if len(excRaw) == 0 || isJSONNull(excRaw) {
		return true
	}
	excSlice, ok := decodeSliceOpt(excRaw)
	return ok && len(excSlice) == 0
}

func (c *client) ownedDetail(ctx context.Context, base string, items, cache map[int64]rawRecord, id int64) (rawRecord, error) {
	if cached, ok := cache[id]; ok {
		return cached, nil
	}
	item := items[id]
	if hasCompleteRulesetDetail(item) {
		return item, nil
	}
	path := fmt.Sprintf("%s/rulesets/%d", base, id)
	raw, err := c.apiGet(ctx, path, false, "")
	if err != nil {
		return nil, err
	}
	return decodeRecord(raw, path)
}

func (c *client) inspectRulesets(ctx context.Context, base string, report record) (owned, ownedTags []int64, byID, cache map[int64]rawRecord, err error) {
	raw, err := c.apiGet(ctx, base+"/rulesets?includes_parents=true&per_page=100", true, "")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	rulesets, err := decodeRecords(raw, base+"/rulesets")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	byID = make(map[int64]rawRecord)
	summaries := make([]record, 0, len(rulesets))
	for _, item := range rulesets {
		id, err := rulesetID(item, base)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		srcType, hasSrc := decodeString(item["source_type"])
		if !hasSrc || srcType == "Repository" {
			byID[id] = item
			tgt, hasTgt := decodeString(item["target"])
			name, _ := decodeString(item["name"])
			if (!hasTgt || tgt == "branch") && name == rulesetName {
				owned = append(owned, id)
			}
			if tgt == "tag" && slices.Contains(tagRulesetNames, name) {
				ownedTags = append(ownedTags, id)
			}
		}
		summaries = append(summaries, record{
			"id":          id,
			"name":        rawValueOrNil(item["name"]),
			"enforcement": rawValueOrNil(item["enforcement"]),
		})
	}
	cache = make(map[int64]rawRecord)
	tagsProtected := false
	for _, item := range rulesets {
		covered, err := c.tagRulesetCoversReleases(ctx, base, item, cache)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if covered {
			tagsProtected = true
			break
		}
	}
	report["rulesets"] = summaries
	report["release_tags_protected"] = tagsProtected
	return owned, ownedTags, byID, cache, nil
}

func (c *client) inspectActions(ctx context.Context, base string, public bool, report record) (rawRecord, error) {
	raw, err := c.apiGet(ctx, base+"/actions/permissions", false, "")
	if err != nil {
		return nil, err
	}
	actions, err := decodeRecord(raw, base+"/actions/permissions")
	if err != nil {
		return nil, err
	}
	report["actions_enabled"] = rawValueOrNil(actions["enabled"])
	report["allowed_actions"] = rawValueOrNil(actions["allowed_actions"])
	report["sha_pinning_required"] = rawValueOrNil(actions["sha_pinning_required"])
	enabledFlag, ok := decodeBool(actions["enabled"])
	if !ok || !enabledFlag {
		return actions, nil
	}
	wfRaw, err := c.apiGet(ctx, base+"/actions/permissions/workflow", false, "")
	if err != nil {
		return nil, err
	}
	wf, err := decodeRecord(wfRaw, base+"/actions/permissions/workflow")
	if err != nil {
		return nil, err
	}
	report["default_workflow_permissions"] = rawValueOrNil(wf["default_workflow_permissions"])
	report["can_approve_pull_request_reviews"] = rawValueOrNil(wf["can_approve_pull_request_reviews"])
	if !public {
		return actions, nil
	}
	apRaw, err := c.apiGet(ctx, base+"/actions/permissions/fork-pr-contributor-approval", false, "")
	if err != nil {
		return nil, err
	}
	ap, err := decodeRecord(apRaw, base+"/actions/permissions/fork-pr-contributor-approval")
	if err != nil {
		return nil, err
	}
	report["fork_pr_approval_policy"] = rawValueOrNil(ap["approval_policy"])
	return actions, nil
}

type publishingInfo struct {
	environments               map[string]rawRecord
	otherPolicies              map[string][]rawRecord
	missingTagPolicies         map[string]struct{}
	publishes                  bool
	environmentsAvailable      bool
	immutableReleasesAvailable bool
}

func (c *client) fetchPublishingEnvs(ctx context.Context, base string, public bool) (map[string]rawRecord, bool, error) {
	envs := make(map[string]rawRecord)
	envRaw, err := c.apiGet(ctx, base+"/environments?per_page=100", true, "environments")
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return envs, false, nil
		}
		return envs, false, err
	}
	items, err := decodeRecords(envRaw, base+"/environments")
	if err != nil {
		return envs, false, err
	}
	for _, item := range items {
		name, _ := decodeString(item["name"])
		lower := strings.ToLower(name)
		if slices.Contains(publishingEnvironments, lower) {
			if _, dup := envs[lower]; dup {
				return nil, false, fmt.Errorf("%s/environments: duplicate environment matching %q", base, lower)
			}
			envs[lower] = item
		}
	}
	return envs, true, nil
}

func (c *client) inspectEnvPolicies(ctx context.Context, base, name string, env rawRecord) (relTags bool, others []rawRecord, err error) {
	policy, ok := decodeRecordOpt(env["deployment_branch_policy"])
	if !ok {
		return false, nil, nil
	}
	custom, okB := decodeBool(policy["custom_branch_policies"])
	if !okB || !custom {
		return false, nil, nil
	}
	return c.deploymentPolicies(ctx, base, name)
}

func (c *client) inspectEnvSecrets(ctx context.Context, base, envName string) (map[string]bool, error) {
	path := base + "/environments/" + url.PathEscape(envName) + "/secrets?per_page=100"
	raw, err := c.apiGet(ctx, path, true, "secrets")
	if err != nil {
		return nil, err
	}
	items, err := decodeRecords(raw, path)
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(items))
	for _, item := range items {
		if name, ok := decodeString(item["name"]); ok && name != "" {
			present[name] = true
		}
	}
	return present, nil
}

func (c *client) inspectPublishing(ctx context.Context, base string, public bool, secrets []string, report record) (publishingInfo, error) {
	info := publishingInfo{
		otherPolicies:              make(map[string][]rawRecord),
		missingTagPolicies:         make(map[string]struct{}),
		immutableReleasesAvailable: true,
	}
	var err error
	info.environments, info.environmentsAvailable, err = c.fetchPublishingEnvs(ctx, base, public)
	if err != nil {
		return info, err
	}
	relRaw, err := c.apiGet(ctx, base+"/releases?per_page=1", false, "")
	if err != nil {
		return info, err
	}
	rels, err := decodeRecords(relRaw, "releases")
	if err != nil {
		return info, err
	}
	hasReleases := len(rels) > 0
	report["releases"] = hasReleases
	info.publishes = hasReleases || len(info.environments) > 0 || len(secrets) > 0
	if public || info.publishes {
		imm, ierr := c.enabled(ctx, base+"/immutable-releases", false)
		switch {
		case ierr == nil:
			report["immutable_releases"] = imm
		case errors.Is(ierr, errForbidden) && !public:
			info.immutableReleasesAvailable = false
		default:
			return info, ierr
		}
	}
	for name, env := range info.environments {
		relTags, others, perr := c.inspectEnvPolicies(ctx, base, name, env)
		if perr != nil {
			return info, perr
		}
		info.otherPolicies[name] = others
		if !relTags {
			info.missingTagPolicies[name] = struct{}{}
		}
		report["environment."+name+".release_tags_only"] = relTags && len(others) == 0
	}
	if len(secrets) > 0 && info.environmentsAvailable {
		present := make(map[string]bool)
		if _, hasRel := info.environments[releaseEnvName]; hasRel {
			present, err = c.inspectEnvSecrets(ctx, base, releaseEnvName)
			if err != nil {
				return info, err
			}
		} else {
			info.missingTagPolicies[releaseEnvName] = struct{}{}
			report["environment."+releaseEnvName+".release_tags_only"] = false
		}
		for _, name := range secrets {
			report["environment."+releaseEnvName+".secret."+name] = present[name]
		}
	}
	return info, nil
}

type protectionInfo struct {
	owned          []int64
	ownedTags      []int64
	available      bool
	ownedDetail    rawRecord
	ownedTagDetail rawRecord
}

func (c *client) inspectProtection(ctx context.Context, base string, repo rawRecord, public bool, report record) (protectionInfo, error) {
	owned, ownedTags, byID, cache, err := c.inspectRulesets(ctx, base, report)
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	branch, ok := decodeString(repo["default_branch"])
	if !ok || branch == "" {
		return protectionInfo{}, fmt.Errorf("%s: missing default_branch", base)
	}
	rawRules, err := c.apiGet(ctx, base+"/rules/branches/"+url.PathEscape(branch)+"?per_page=100", true, "")
	if err != nil {
		if errors.Is(err, errForbidden) && !public {
			return protectionInfo{}, nil
		}
		return protectionInfo{}, err
	}
	rules, err := decodeRecords(rawRules, base+"/rules/branches/"+branch)
	if err != nil {
		return protectionInfo{}, err
	}
	present := make(map[string]bool)
	for _, r := range rules {
		if t, okT := decodeString(r["type"]); okT {
			present[t] = true
		}
	}
	branchProtected := true
	for _, req := range defaultBranchRules {
		if !present[req] {
			branchProtected = false
			break
		}
	}
	report["default_branch_protected"] = branchProtected
	info := protectionInfo{owned: owned, ownedTags: ownedTags, available: true}
	if len(owned) == 1 && !branchProtected {
		info.ownedDetail, err = c.ownedDetail(ctx, base, byID, cache, owned[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	tagsProtected, _ := report["release_tags_protected"].(bool)
	if len(ownedTags) == 1 && !tagsProtected {
		info.ownedTagDetail, err = c.ownedDetail(ctx, base, byID, cache, ownedTags[0])
		if err != nil {
			return protectionInfo{}, err
		}
	}
	return info, nil
}

func (c *client) inspect(ctx context.Context, repository string, secrets []string) (repoState, error) {
	base := "repos/" + repository
	rawRepo, err := c.apiGet(ctx, base, false, "")
	if err != nil {
		return repoState{}, err
	}
	repo, err := decodeRecord(rawRepo, base)
	if err != nil {
		return repoState{}, err
	}
	vis, _ := decodeString(repo["visibility"])
	public := vis == "public"
	analysis, _ := decodeRecordOpt(repo["security_and_analysis"])
	statusOf := func(name string) any {
		sub, ok := decodeRecordOpt(analysis[name])
		if !ok {
			return nil
		}
		return rawValueOrNil(sub["status"])
	}
	vulnAlerts, err := c.enabled(ctx, base+"/vulnerability-alerts", true)
	if err != nil {
		return repoState{}, err
	}
	autoSec, err := c.enabled(ctx, base+"/automated-security-fixes", false)
	if err != nil {
		return repoState{}, err
	}
	report := record{
		"visibility":                      rawValueOrNil(repo["visibility"]),
		"default_branch":                  rawValueOrNil(repo["default_branch"]),
		"secret_scanning":                 statusOf("secret_scanning"),
		"secret_scanning_push_protection": statusOf("secret_scanning_push_protection"),
		"vulnerability_alerts":            vulnAlerts,
		"automated_security_fixes":        autoSec,
	}
	for k := range mergePolicy {
		report[k] = rawValueOrNil(repo[k])
	}
	for _, f := range features {
		report["has_"+f] = rawValueOrNil(repo["has_"+f])
	}
	actions, err := c.inspectActions(ctx, base, public, report)
	if err != nil {
		return repoState{}, err
	}
	pub, err := c.inspectPublishing(ctx, base, public, secrets, report)
	if err != nil {
		return repoState{}, err
	}
	if public {
		pvrPath := base + "/private-vulnerability-reporting"
		rawPVR, err := c.apiGet(ctx, pvrPath, false, "")
		if err != nil {
			return repoState{}, err
		}
		pvr, err := decodeRecord(rawPVR, pvrPath)
		if err != nil {
			return repoState{}, err
		}
		report["private_vulnerability_reporting"] = rawValueOrNil(pvr["enabled"])
	}
	prot, err := c.inspectProtection(ctx, base, repo, public, report)
	if err != nil {
		return repoState{}, err
	}
	ssStatus := statusOf("secret_scanning")
	hasSS := public || (ssStatus != nil && ssStatus != "")
	if b, isBool := ssStatus.(bool); isBool && !b {
		hasSS = public
	}
	return repoState{
		repository:                 repository,
		public:                     public,
		secretScanning:             hasSS,
		actions:                    actions,
		environments:               pub.environments,
		publishes:                  pub.publishes,
		otherPolicies:              pub.otherPolicies,
		ownedRulesets:              prot.owned,
		ownedTagRulesets:           prot.ownedTags,
		report:                     report,
		missingTagPolicies:         pub.missingTagPolicies,
		rulesetsAvailable:          prot.available,
		environmentsAvailable:      pub.environmentsAvailable,
		immutableReleasesAvailable: pub.immutableReleasesAvailable,
		ownedRulesetDetail:         prot.ownedDetail,
		ownedTagRulesetDetail:      prot.ownedTagDetail,
	}, nil
}
