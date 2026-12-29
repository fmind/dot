// Package github checks or applies solo-maintainer GitHub settings baselines via gh.
package github

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fmind/dot/dot/internal/app"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/secret"
)

var (
	ownerRE = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)
	repoRE  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*/[A-Za-z0-9._-]+$`)
)

// FieldChange encodes one [before, after] state transition in apply reports.
type FieldChange struct {
	Before any
	After  any
}

// MarshalJSON serializes FieldChange as a two-element JSON array [before, after].
func (fc FieldChange) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{fc.Before, fc.After})
}

// BaselineOptions configures `dot tool github baseline`.
type BaselineOptions struct {
	Repository     string
	Owner          string
	Workers        int
	Apply          bool
	Check          bool
	Disable        []string
	Secrets        []string
	SkipSHAPinning bool
	Quiet          bool
}

// PlannedWriteSummary describes a single planned GitHub API write.
type PlannedWriteSummary struct {
	Method string `json:"method"`
	Path   string `json:"path"`
}

// RepoReport is the JSON output for one repository check or apply run.
type RepoReport struct {
	Repository    string                 `json:"repository"`
	State         *BaselineState         `json:"state,omitempty"`
	Notes         []string               `json:"notes"`
	Drift         []string               `json:"drift"`
	Changed       map[string]FieldChange `json:"changed,omitempty"`
	SecretsSynced []string               `json:"secrets_synced,omitempty"`
	PlannedWrites []PlannedWriteSummary  `json:"planned_writes,omitempty"`
	Error         string                 `json:"error,omitempty"`
	OK            *bool                  `json:"ok,omitempty"`
}

// OwnerReport is the JSON output for `--owner` mode.
type OwnerReport struct {
	Owner        string       `json:"owner"`
	Total        int          `json:"total"`
	Clean        int          `json:"clean"`
	Drifted      int          `json:"drifted"`
	Errors       int          `json:"errors"`
	Repositories []RepoReport `json:"repositories"`
}

func validateOptions(opts BaselineOptions) error {
	if opts.Apply && opts.Check {
		return errs.NewUsage("cannot combine --apply and --check")
	}
	if (opts.Repository != "") == (opts.Owner != "") {
		return errs.NewUsage("specify either OWNER/REPO or --owner OWNER")
	}
	if opts.Workers < 1 || opts.Workers > maxWorkersLimit {
		return errs.NewUsage(fmt.Sprintf("expected integer between 1 and %d, got %d", maxWorkersLimit, opts.Workers))
	}
	if opts.Owner != "" && !ownerRE.MatchString(opts.Owner) {
		return errs.NewUsage(fmt.Sprintf("expected OWNER, got %q", opts.Owner))
	}
	if opts.Repository != "" {
		_, slug, _ := strings.Cut(opts.Repository, "/")
		if !repoRE.MatchString(opts.Repository) || slug == "." || slug == ".." {
			return errs.NewUsage(fmt.Sprintf("expected OWNER/REPO, got %q", opts.Repository))
		}
	}
	for _, f := range opts.Disable {
		if !slices.Contains(features, f) {
			return errs.NewUsage(fmt.Sprintf("invalid --disable feature %q (expected one of %s)", f, strings.Join(features, ", ")))
		}
	}
	if len(opts.Secrets) > 0 && opts.Owner != "" {
		return errs.NewUsage("cannot combine --secret with --owner")
	}
	for _, name := range opts.Secrets {
		if err := secret.ValidateName(name); err != nil {
			return errs.NewUsage(err.Error())
		}
	}
	return nil
}

func uniqueStrings(in []string) []string {
	var out []string
	for _, v := range in {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func releaseEnvActualName(st repoState) string {
	if env, ok := st.environments[releaseEnvName]; ok && env.name != "" {
		return env.name
	}
	return releaseEnvName
}

func driftFor(st repoState, opts BaselineOptions) (drift []string, bp baselinePlan, err error) {
	bp, err = plan(st, opts)
	if err != nil {
		return nil, baselinePlan{}, err
	}
	actual := st.state.fieldMap()
	for _, k := range slices.Sorted(maps.Keys(bp.expected)) {
		wantJSON := string(bp.expected[k])
		gotJSON := string(actual[k])
		if gotJSON == "" {
			gotJSON = "null"
		}
		if wantJSON != gotJSON {
			drift = append(drift, fmt.Sprintf("%s: expected %s, found %s", k, wantJSON, gotJSON))
		}
	}
	if prob := duplicates(st); prob != "" {
		drift = append(drift, prob)
	}
	if len(opts.Secrets) > 0 && !st.environmentsAvailable {
		drift = append(drift, "environment "+releaseEnvName+": unavailable on this repository plan (HTTP 403); cannot verify release secrets")
	}
	drift = append(drift, leftoverPolicies(st)...)
	return drift, bp, nil
}

func resolveRequestedSecrets(state *app.State, names []string) (map[string]string, error) {
	if len(names) == 0 {
		return map[string]string{}, nil
	}
	home, err := state.ResolveHome()
	if err != nil {
		return nil, err
	}
	resolved := make(map[string]string, len(names))
	for _, name := range names {
		val, _, err := secret.Resolve(home, name)
		if err != nil {
			return nil, err
		}
		resolved[name] = val
	}
	return resolved, nil
}

func applyBaselineWrites(ctx context.Context, c *client, st repoState, opts BaselineOptions, bp baselinePlan) error {
	if bp.needsRepoEdit {
		args := []string{"repo", "edit", st.repository}
		args = append(args, mergeFlags...)
		for _, f := range uniqueStrings(opts.Disable) {
			args = append(args, "--enable-"+f+"=false")
		}
		if st.secretScanning {
			args = append(args, "--enable-secret-scanning", "--enable-secret-scanning-push-protection")
		}
		if _, err := c.gh(ctx, nil, args...); err != nil {
			return err
		}
	}
	for _, w := range bp.writes {
		if err := c.write(ctx, w.method, w.path, w.body); err != nil {
			return err
		}
	}
	return nil
}

func applyState(ctx context.Context, c *client, st repoState, opts BaselineOptions, writeBaseline bool, bp baselinePlan, resolvedSecrets map[string]string) error {
	if prob := duplicates(st); prob != "" {
		return errors.New(prob + "; nothing was changed")
	}
	if writeBaseline {
		if err := applyBaselineWrites(ctx, c, st, opts, bp); err != nil {
			return err
		}
	}
	envName := releaseEnvActualName(st)
	for _, name := range bp.secretWrites {
		if err := c.setEnvSecret(ctx, st.repository, envName, name, resolvedSecrets[name]); err != nil {
			return err
		}
	}
	return nil
}

type repoCheckResult struct {
	after   repoState
	applied bool
	drift   []string
	bp      baselinePlan
	synced  []string
}

func applyOrCheckRepo(ctx context.Context, state *app.State, c *client, before repoState, repository string, opts BaselineOptions) (repoCheckResult, error) {
	drift, bp, err := driftFor(before, opts)
	if err != nil {
		return repoCheckResult{}, err
	}
	if !opts.Apply || (len(drift) == 0 && len(opts.Secrets) == 0) {
		return repoCheckResult{after: before, drift: drift, bp: bp}, nil
	}
	var resolvedSecrets map[string]string
	if len(opts.Secrets) > 0 {
		if !before.environmentsAvailable {
			return repoCheckResult{}, errors.New("release environment is unavailable on this repository plan; refusing to sync secrets")
		}
		if len(before.otherPolicies[releaseEnvName]) > 0 {
			return repoCheckResult{}, fmt.Errorf("environment %s: unexpected deployment policies; refusing to sync secrets", releaseEnvName)
		}
		resolvedSecrets, err = resolveRequestedSecrets(state, bp.secretWrites)
		if err != nil {
			return repoCheckResult{}, err
		}
	}
	if err := applyState(ctx, c, before, opts, len(drift) > 0, bp, resolvedSecrets); err != nil {
		return repoCheckResult{}, err
	}
	synced := slices.Clone(bp.secretWrites)
	after, err := c.inspect(ctx, repository, opts.Secrets)
	if err != nil {
		return repoCheckResult{}, err
	}
	drift, bp, err = driftFor(after, opts)
	if err != nil {
		return repoCheckResult{}, err
	}
	return repoCheckResult{after: after, applied: true, drift: drift, bp: bp, synced: synced}, nil
}

func runRepository(ctx context.Context, state *app.State, c *client, repository string, opts BaselineOptions) (RepoReport, bool, error) {
	before, err := c.inspect(ctx, repository, opts.Secrets)
	if err != nil {
		return RepoReport{}, false, err
	}
	if prob := duplicates(before); prob != "" {
		if opts.Apply {
			return RepoReport{}, false, errors.New(prob + "; nothing was changed")
		}
		return RepoReport{
			Repository:    repository,
			State:         &before.state,
			Notes:         []string{},
			Drift:         []string{prob},
			PlannedWrites: []PlannedWriteSummary{},
		}, true, nil
	}
	res, err := applyOrCheckRepo(ctx, state, c, before, repository, opts)
	if err != nil {
		return RepoReport{}, false, err
	}
	after, applied, drift, bp := res.after, res.applied, res.drift, res.bp
	notes := bp.notes
	if notes == nil {
		notes = []string{}
	}
	if drift == nil {
		drift = []string{}
	}
	rep := RepoReport{
		Repository: repository,
		State:      &after.state,
		Notes:      notes,
		Drift:      drift,
	}
	if opts.Apply {
		changed := make(map[string]FieldChange)
		if applied {
			beforeMap := before.state.fieldMap()
			afterMap := after.state.fieldMap()
			for k, v := range afterMap {
				if string(beforeMap[k]) != string(v) {
					changed[k] = FieldChange{Before: rawOrNil(beforeMap[k]), After: rawOrNil(v)}
				}
			}
		}
		rep.Changed = changed
		rep.SecretsSynced = res.synced
	} else if len(bp.writes) > 0 || len(bp.secretWrites) > 0 {
		pw := make([]PlannedWriteSummary, 0, len(bp.writes)+len(bp.secretWrites))
		for _, w := range bp.writes {
			pw = append(pw, PlannedWriteSummary{Method: w.method, Path: w.path})
		}
		envEscaped := url.PathEscape(releaseEnvActualName(after))
		for _, name := range bp.secretWrites {
			pw = append(pw, PlannedWriteSummary{Method: "SECRET", Path: fmt.Sprintf("repos/%s/environments/%s/secrets/%s", repository, envEscaped, name)})
		}
		rep.PlannedWrites = pw
	}
	return rep, len(drift) > 0, nil
}

func listOwnerRepos(ctx context.Context, c *client, owner string) ([]string, error) {
	raw, err := c.gh(ctx, nil, "repo", "list", "--no-archived", "--limit", strconv.Itoa(ownerRepoLimit), "--json", "nameWithOwner", "--", owner)
	if err != nil {
		return nil, err
	}
	var reposRaw []ghOwnerRepo
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &reposRaw); err != nil {
		return nil, fmt.Errorf("gh repo list %s: expected a JSON array: %w", owner, err)
	}
	if len(reposRaw) >= ownerRepoLimit {
		return nil, fmt.Errorf("gh repo list %s: reached --limit %d; refusing partial owner audit", owner, ownerRepoLimit)
	}
	repos := make([]string, 0, len(reposRaw))
	for _, entry := range reposRaw {
		name := entry.NameWithOwner
		if name == "" || !repoRE.MatchString(name) {
			return nil, fmt.Errorf("gh repo list %s: invalid repository name %q", owner, name)
		}
		repoOwner, slug, _ := strings.Cut(name, "/")
		if !strings.EqualFold(repoOwner, owner) || slug == "." || slug == ".." {
			return nil, fmt.Errorf("gh repo list %s: unexpected repository owner in %q", owner, name)
		}
		repos = append(repos, name)
	}
	slices.SortFunc(repos, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return repos, nil
}

func runOwner(ctx context.Context, state *app.State, c *client, opts BaselineOptions) error {
	repos, err := listOwnerRepos(ctx, c, opts.Owner)
	if err != nil {
		return err
	}
	type outcome struct {
		rep     RepoReport
		drifted bool
		failed  bool
	}
	outcomes, err := runner.RunParallel(ctx, opts.Workers, repos, func(gctx context.Context, repo string) (outcome, error) {
		rep, drifted, rerr := runRepository(gctx, state, c, repo, opts)
		if rerr != nil {
			if cerr := runner.CanceledErr(gctx, rerr); cerr != nil {
				return outcome{}, cerr
			}
			return outcome{
				rep:    RepoReport{Repository: repo, OK: new(false), Error: rerr.Error()},
				failed: true,
			}, nil
		}
		return outcome{rep: rep, drifted: drifted}, nil
	})
	if err != nil {
		return err
	}
	slices.SortFunc(outcomes, func(a, b outcome) int {
		return strings.Compare(strings.ToLower(a.rep.Repository), strings.ToLower(b.rep.Repository))
	})
	var drifted, errsCount int
	reps := make([]RepoReport, 0, len(outcomes))
	for _, o := range outcomes {
		if o.failed {
			errsCount++
		} else if o.drifted {
			drifted++
		}
		if opts.Quiet && !o.failed && !o.drifted {
			continue
		}
		reps = append(reps, o.rep)
	}
	summary := OwnerReport{
		Owner:        opts.Owner,
		Total:        len(outcomes),
		Clean:        len(outcomes) - drifted - errsCount,
		Drifted:      drifted,
		Errors:       errsCount,
		Repositories: reps,
	}
	if err := report.WriteJSON(state.Stdout, summary); err != nil {
		return err
	}
	if drifted > 0 || errsCount > 0 {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}

// RunBaseline executes `dot tool github baseline`, emitting JSON on stdout and SilentExitError(1) on drift or repo errors.
func RunBaseline(ctx context.Context, state *app.State, opts BaselineOptions) error {
	if err := validateOptions(opts); err != nil {
		return err
	}
	opts.Secrets = uniqueStrings(opts.Secrets)
	c := newClient(state.Runner)
	if opts.Owner != "" {
		return runOwner(ctx, state, c, opts)
	}
	rep, drifted, err := runRepository(ctx, state, c, opts.Repository, opts)
	if err != nil {
		return err
	}
	if opts.Quiet && !drifted {
		rep.State = nil
		rep.Notes = []string{}
		rep.PlannedWrites = nil
	}
	if err := report.WriteJSON(state.Stdout, rep); err != nil {
		return err
	}
	if drifted {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
