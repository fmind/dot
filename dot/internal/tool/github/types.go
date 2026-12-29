package github

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const (
	releaseEnvName    = "release"
	productionEnvName = "production"
	releaseTags       = "v*"
	rulesetName       = "Protect default branch"
	tagRulesetName    = "Protect release tags"
	ownerRepoLimit    = 1000
	maxWorkersLimit   = 16
)

var (
	features               = []string{"issues", "wiki", "projects", "discussions"}
	publishingEnvironments = []string{"pypi", "release"}
	tagRulesetNames        = []string{tagRulesetName, "Immutable release tags", "Immutable version tags"}
	mergeFlags             = []string{
		"--delete-branch-on-merge",
		"--enable-squash-merge",
		"--squash-merge-commit-message", "pr-title-description",
		"--enable-merge-commit=false",
		"--enable-rebase-merge=false",
		"--allow-update-branch",
	}
)

type secretTarget struct {
	Env  string
	Name string
}

// RulesetSummary summarizes one repository ruleset entry in baseline state output.
type RulesetSummary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Enforcement string `json:"enforcement"`
}

// BaselineState holds the typed snapshot of repository settings inspected by baseline.
type BaselineState struct {
	Visibility                 string
	DefaultBranch              string
	SecretScanning             jsontext.Value
	SecretScanningPushProt     jsontext.Value
	VulnerabilityAlerts        bool
	AutomatedSecurityFixes     bool
	DeleteBranchOnMerge        *bool
	AllowSquashMerge           *bool
	AllowMergeCommit           *bool
	AllowRebaseMerge           *bool
	AllowUpdateBranch          *bool
	SquashMergeCommitTitle     *string
	SquashMergeCommitMessage   *string
	HasIssues                  *bool
	HasWiki                    *bool
	HasProjects                *bool
	HasDiscussions             *bool
	ActionsEnabled             *bool
	AllowedActions             *string
	SHAPinningRequired         *bool
	DefaultWorkflowPermissions *string
	CanApprovePRReviews        *bool
	ForkPRApprovalPolicy       *string
	Releases                   bool
	ImmutableReleases          *bool
	PrivateVulnReporting       *bool
	HasRulesets                bool
	Rulesets                   []RulesetSummary
	ReleaseTagsProtected       *bool
	DefaultBranchProtected     *bool
	EnvironmentReleaseTagsOnly map[string]bool
	EnvironmentSecrets         map[secretTarget]bool
}

// MarshalJSON encodes BaselineState into the stable flat JSON schema used by baseline reports.
func (s BaselineState) MarshalJSON() ([]byte, error) {
	entries := s.toEntries()
	slices.SortFunc(entries, func(a, b stateEntry) int {
		return strings.Compare(a.key, b.key)
	})
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return nil, err
	}
	for _, e := range entries {
		if err := enc.WriteToken(jsontext.String(e.key)); err != nil {
			return nil, err
		}
		if err := json.MarshalEncode(enc, e.val); err != nil {
			return nil, err
		}
	}
	if err := enc.WriteToken(jsontext.EndObject); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func (s BaselineState) toEntries() []stateEntry {
	entries := []stateEntry{
		{key: "visibility", val: nullableStringVal(s.Visibility)},
		{key: "default_branch", val: nullableStringVal(s.DefaultBranch)},
		{key: "secret_scanning", val: rawOrNil(s.SecretScanning)},
		{key: "secret_scanning_push_protection", val: rawOrNil(s.SecretScanningPushProt)},
		{key: "vulnerability_alerts", val: s.VulnerabilityAlerts},
		{key: "automated_security_fixes", val: s.AutomatedSecurityFixes},
		{key: "delete_branch_on_merge", val: boolPtrVal(s.DeleteBranchOnMerge)},
		{key: "allow_squash_merge", val: boolPtrVal(s.AllowSquashMerge)},
		{key: "allow_merge_commit", val: boolPtrVal(s.AllowMergeCommit)},
		{key: "allow_rebase_merge", val: boolPtrVal(s.AllowRebaseMerge)},
		{key: "allow_update_branch", val: boolPtrVal(s.AllowUpdateBranch)},
		{key: "squash_merge_commit_title", val: strPtrVal(s.SquashMergeCommitTitle)},
		{key: "squash_merge_commit_message", val: strPtrVal(s.SquashMergeCommitMessage)},
		{key: "has_issues", val: boolPtrVal(s.HasIssues)},
		{key: "has_wiki", val: boolPtrVal(s.HasWiki)},
		{key: "has_projects", val: boolPtrVal(s.HasProjects)},
		{key: "has_discussions", val: boolPtrVal(s.HasDiscussions)},
		{key: "actions_enabled", val: boolPtrVal(s.ActionsEnabled)},
		{key: "allowed_actions", val: strPtrVal(s.AllowedActions)},
		{key: "sha_pinning_required", val: boolPtrVal(s.SHAPinningRequired)},
		{key: "releases", val: s.Releases},
	}
	if s.DefaultWorkflowPermissions != nil || s.CanApprovePRReviews != nil || (s.ActionsEnabled != nil && *s.ActionsEnabled) {
		entries = append(entries,
			stateEntry{key: "default_workflow_permissions", val: strPtrVal(s.DefaultWorkflowPermissions)},
			stateEntry{key: "can_approve_pull_request_reviews", val: boolPtrVal(s.CanApprovePRReviews)},
		)
	}
	if s.ForkPRApprovalPolicy != nil {
		entries = append(entries, stateEntry{key: "fork_pr_approval_policy", val: *s.ForkPRApprovalPolicy})
	}
	if s.ImmutableReleases != nil {
		entries = append(entries, stateEntry{key: "immutable_releases", val: *s.ImmutableReleases})
	}
	if s.PrivateVulnReporting != nil {
		entries = append(entries, stateEntry{key: "private_vulnerability_reporting", val: *s.PrivateVulnReporting})
	}
	if s.HasRulesets {
		rs := s.Rulesets
		if rs == nil {
			rs = []RulesetSummary{}
		}
		entries = append(entries,
			stateEntry{key: "rulesets", val: rs},
			stateEntry{key: "release_tags_protected", val: boolPtrVal(s.ReleaseTagsProtected)},
		)
		if s.DefaultBranchProtected != nil {
			entries = append(entries, stateEntry{key: "default_branch_protected", val: *s.DefaultBranchProtected})
		}
	}
	for _, k := range slices.Sorted(maps.Keys(s.EnvironmentReleaseTagsOnly)) {
		entries = append(entries, stateEntry{key: "environment." + k + ".release_tags_only", val: s.EnvironmentReleaseTagsOnly[k]})
	}
	secretKeys := slices.SortedFunc(maps.Keys(s.EnvironmentSecrets), func(a, b secretTarget) int {
		if c := strings.Compare(a.Env, b.Env); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, k := range secretKeys {
		entries = append(entries, stateEntry{key: "environment." + k.Env + ".secret." + k.Name, val: s.EnvironmentSecrets[k]})
	}
	return entries
}

type stateEntry struct {
	key string
	val any
}

func nullableStringVal(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func boolPtrVal(p *bool) any {
	if p == nil {
		return nil
	}
	return *p
}

func strPtrVal(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func rawOrNil(raw jsontext.Value) any {
	if isJSONNull(raw) {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func (s BaselineState) fieldMap() map[string]jsontext.Value {
	entries := s.toEntries()
	out := make(map[string]jsontext.Value, len(entries))
	for _, e := range entries {
		b, err := json.Marshal(e.val)
		if err != nil {
			out[e.key] = jsontext.Value("null")
			continue
		}
		out[e.key] = jsontext.Value(b)
	}
	return out
}

type ghSecurityStatus struct {
	Status jsontext.Value `json:"status"`
}

type ghSecurityAnalysis struct {
	SecretScanning               *ghSecurityStatus `json:"secret_scanning"`
	SecretScanningPushProtection *ghSecurityStatus `json:"secret_scanning_push_protection"`
}

type ghRepoResponse struct {
	Visibility               string              `json:"visibility"`
	DefaultBranch            string              `json:"default_branch"`
	SecurityAndAnalysis      *ghSecurityAnalysis `json:"security_and_analysis"`
	DeleteBranchOnMerge      *bool               `json:"delete_branch_on_merge"`
	AllowSquashMerge         *bool               `json:"allow_squash_merge"`
	AllowMergeCommit         *bool               `json:"allow_merge_commit"`
	AllowRebaseMerge         *bool               `json:"allow_rebase_merge"`
	AllowUpdateBranch        *bool               `json:"allow_update_branch"`
	SquashMergeCommitTitle   *string             `json:"squash_merge_commit_title"`
	SquashMergeCommitMessage *string             `json:"squash_merge_commit_message"`
	HasIssues                *bool               `json:"has_issues"`
	HasWiki                  *bool               `json:"has_wiki"`
	HasProjects              *bool               `json:"has_projects"`
	HasDiscussions           *bool               `json:"has_discussions"`
}

type ghEnabledResponse struct {
	Enabled *bool `json:"enabled"`
}

type ghActionsPermissions struct {
	Enabled            *bool   `json:"enabled"`
	AllowedActions     *string `json:"allowed_actions"`
	SHAPinningRequired *bool   `json:"sha_pinning_required"`
}

type ghWorkflowPermissions struct {
	DefaultWorkflowPermissions *string `json:"default_workflow_permissions"`
	CanApprovePRReviews        *bool   `json:"can_approve_pull_request_reviews"`
}

type ghForkPRApproval struct {
	ApprovalPolicy *string `json:"approval_policy"`
}

type ghBranchPolicy struct {
	ID   jsontext.Value `json:"id"`
	Name string         `json:"name"`
	Type string         `json:"type"`
}

type ghDeploymentBranchPolicy struct {
	ProtectedBranches    *bool `json:"protected_branches"`
	CustomBranchPolicies *bool `json:"custom_branch_policies"`
}

type ghReviewerRef struct {
	ID jsontext.Value `json:"id"`
}

type ghEnvReviewerEntry struct {
	Type     string        `json:"type"`
	Reviewer ghReviewerRef `json:"reviewer"`
}

type ghProtectionRule struct {
	Type              string               `json:"type"`
	WaitTimer         jsontext.Value       `json:"wait_timer"`
	PreventSelfReview *bool                `json:"prevent_self_review"`
	Reviewers         []ghEnvReviewerEntry `json:"reviewers"`
}

type ghEnvironment struct {
	Name                   string                    `json:"name"`
	CanAdminsBypass        *bool                     `json:"can_admins_bypass"`
	ProtectionRules        []ghProtectionRule        `json:"protection_rules"`
	DeploymentBranchPolicy *ghDeploymentBranchPolicy `json:"deployment_branch_policy"`
}

type ghSecretItem struct {
	Name string `json:"name"`
}

type ghContentEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
}

type ghContentFile struct {
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
}

type ghRulesetConditions struct {
	RefName *ghRulesetRefName `json:"ref_name"`
}

type ghRulesetRefName struct {
	Include []string       `json:"include"`
	Exclude jsontext.Value `json:"exclude"`
}

type ghRulesetRuleType struct {
	Type string `json:"type"`
}

type ghRulesetItem struct {
	ID          jsontext.Value       `json:"id"`
	Name        string               `json:"name"`
	Enforcement string               `json:"enforcement"`
	SourceType  *string              `json:"source_type"`
	Target      *string              `json:"target"`
	Conditions  *ghRulesetConditions `json:"conditions"`
	Rules       []jsontext.Value     `json:"rules"`
}

type ghOwnerRepo struct {
	NameWithOwner string `json:"nameWithOwner"`
}

type envInfo struct {
	key  string
	name string
	raw  *ghEnvironment
}

type repoState struct {
	repository                 string
	defaultBranch              string
	public                     bool
	secretScanning             bool
	actions                    ghActionsPermissions
	environments               map[string]envInfo
	productionEnv              *envInfo
	secretTargets              []secretTarget
	workflowProblems           []string
	productionProblems         []string
	publishes                  bool
	otherPolicies              map[string][]ghBranchPolicy
	ownedRulesets              []int64
	ownedTagRulesets           []int64
	state                      BaselineState
	missingTagPolicies         map[string]struct{}
	rulesetsAvailable          bool
	environmentsAvailable      bool
	immutableReleasesAvailable bool
	ownedRulesetDetail         *ghRulesetItem
	ownedTagRulesetDetail      *ghRulesetItem
}

type actionsPermissionsReq struct {
	Enabled            bool    `json:"enabled"`
	SHAPinningRequired bool    `json:"sha_pinning_required"`
	AllowedActions     *string `json:"allowed_actions,omitempty"`
}

type workflowPermissionsReq struct {
	DefaultWorkflowPermissions string `json:"default_workflow_permissions"`
	CanApprovePRReviews        bool   `json:"can_approve_pull_request_reviews"`
}

type forkPRApprovalReq struct {
	ApprovalPolicy string `json:"approval_policy"`
}

type branchPolicyReq struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type reviewerReq struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
}

type deploymentBranchPolicyReq struct {
	ProtectedBranches    bool `json:"protected_branches"`
	CustomBranchPolicies bool `json:"custom_branch_policies"`
}

type environmentReq struct {
	WaitTimer              *int64                    `json:"wait_timer,omitempty"`
	PreventSelfReview      *bool                     `json:"prevent_self_review,omitempty"`
	CanAdminsBypass        *bool                     `json:"can_admins_bypass,omitempty"`
	Reviewers              []reviewerReq             `json:"reviewers,omitempty"`
	DeploymentBranchPolicy deploymentBranchPolicyReq `json:"deployment_branch_policy"`
}

type rulesetReq struct {
	Name         string              `json:"name"`
	Target       string              `json:"target"`
	Enforcement  string              `json:"enforcement"`
	Conditions   ghRulesetConditions `json:"conditions"`
	Rules        []jsontext.Value    `json:"rules"`
	BypassActors []jsontext.Value    `json:"bypass_actors"`
}

type plannedWrite struct {
	method string
	path   string
	body   any
}

func isJSONNull(raw jsontext.Value) bool {
	return len(raw) == 0 || raw.Kind() == 'n'
}

func decodeStrictInt(raw jsontext.Value) (int64, bool) {
	if raw.Kind() != '0' {
		return 0, false
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.ContainsAny(trimmed, ".eE") {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(trimmed, &n); err != nil {
		return 0, false
	}
	return n, true
}

func mustRawRule(ruleType string) jsontext.Value {
	return jsontext.Value(`{"type":` + strconv.Quote(ruleType) + `}`)
}

func formatInt64List(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ", ")
}

func formatPolicyID(raw jsontext.Value) string {
	if idInt, ok := decodeStrictInt(raw); ok {
		return strconv.FormatInt(idInt, 10)
	}
	return fmt.Sprintf("%v", rawOrNil(raw))
}
