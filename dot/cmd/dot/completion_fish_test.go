package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRenderFishCompletionDeclarative(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"dot", "completion", "fish"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("dot completion fish = (%d, %q, %q)", code, stdout.String(), stderr.String())
	}
	out := stdout.String()
	if strings.Contains(out, "--generate-shell-completion") {
		t.Fatalf("expected declarative completions without --generate-shell-completion:\n%s", out)
	}
	for _, want := range []string{
		"complete -c dot -e",
		"complete -c dot -l color -r -d ",
		"complete -c dot -f -n 'not __fish_seen_subcommand_from chat-body diff docs-text draft drive-upload privacy pull repo skill status trust'",
		"complete -c dot -n 'not __fish_seen_subcommand_from check config context doctor login privacy pull review secret status sync tool trust' -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from config' -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from config; and not __fish_seen_subcommand_from init' -l check -d ",
		"complete -c dot -n '__fish_seen_subcommand_from config; and not __fish_seen_subcommand_from init' -s q -l quiet -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from config; and not __fish_seen_subcommand_from init' -a init -d ",
		"complete -c dot -n '__fish_seen_subcommand_from check; and __fish_seen_subcommand_from diff' -l staged -d ",
		"complete -c dot -n '__fish_seen_subcommand_from doctor' -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from doctor' -l only -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from doctor' -l timeout -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login' -l timeout -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from status' -l timeout -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from pull' -l timeout -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l fail-on -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -s n -l dry-run -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -s q -l quiet -d ",
		"complete -c dot -n '__fish_seen_subcommand_from check; and __fish_seen_subcommand_from repo' -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s p -l project -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l source -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l check -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l details -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s q -l quiet -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s j -l json -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from diff repo skill' -a skill -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from diff repo skill' -a diff -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from diff repo skill' -a repo -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a gcp -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a github -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a workspace -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login; and __fish_seen_subcommand_from github' -l grant -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login; and __fish_seen_subcommand_from workspace' -l grant -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from pull' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from sync' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from trust' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from trust' -l list -d ",
		"complete -c dot -n '__fish_seen_subcommand_from trust' -l prune -d ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, cmd := range []string{"check", "config", "context", "doctor", "login", "privacy", "pull", "review", "secret", "status", "sync", "tool", "trust"} {
		if !strings.Contains(out, " -a "+cmd+" -d ") {
			t.Fatalf("missing top-level command %q in:\n%s", cmd, out)
		}
	}
	for _, want := range []string{
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and not __fish_seen_subcommand_from github gws mail mise' -a github -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from github; and not __fish_seen_subcommand_from baseline' -a baseline -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from gws; and not __fish_seen_subcommand_from chat-body docs-text drive-upload' -a drive-upload -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mail; and __fish_seen_subcommand_from draft' -s a -l attach -rF -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mise; and not __fish_seen_subcommand_from audit' -a audit -d ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, want := range []string{
		"complete -c dot -f -n '__fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from check delete exec list set' -a check -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from check delete exec list set' -a delete -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from check delete exec list set' -a exec -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from check delete exec list set' -a list -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from secret; and not __fish_seen_subcommand_from check delete exec list set' -a set -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret; and __fish_seen_subcommand_from check' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret; and __fish_seen_subcommand_from delete' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret; and __fish_seen_subcommand_from list' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from github; and __fish_seen_subcommand_from baseline' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from gws; and __fish_seen_subcommand_from chat-body' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from gws; and __fish_seen_subcommand_from docs-text' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mail; and __fish_seen_subcommand_from draft' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from gws; and __fish_seen_subcommand_from drive-upload' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mise; and __fish_seen_subcommand_from audit' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from doctor' -l details -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l extract -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l schema -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l effort -r -d ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, retired := range []string{
		"__fish_seen_subcommand_from secret; and __fish_seen_subcommand_from exec' -s j -l json",
		"__fish_seen_subcommand_from secret; and __fish_seen_subcommand_from set' -s j -l json",
	} {
		if strings.Contains(out, retired) {
			t.Fatalf("unexpected -j/--json completion %q in:\n%s", retired, out)
		}
	}
	for _, hidden := range []string{" -a completion -d ", " -a help -d ", "needs-attention"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("hidden command or retired flag %q leaked into completions:\n%s", hidden, out)
		}
	}
	for _, noCfg := range []string{
		"__fish_seen_subcommand_from context' -s c -l config",
		"__fish_seen_subcommand_from secret' -s c -l config",
		"__fish_seen_subcommand_from sync' -s c -l config",
		"__fish_seen_subcommand_from tool' -s c -l config",
		"__fish_seen_subcommand_from diff' -s c -l config",
		"__fish_seen_subcommand_from skill' -s c -l config",
		"config; and __fish_seen_subcommand_from init' -l check",
		"config; and __fish_seen_subcommand_from init' -s q -l quiet",
	} {
		if strings.Contains(out, noCfg) {
			t.Fatalf("config-free command leaked -c/--config completion %q:\n%s", noCfg, out)
		}
	}
	// Root-only -V/--version must appear exactly once, guarded by `not __fish_seen_subcommand_from`.
	if got := strings.Count(out, "-l version"); got != 1 {
		t.Fatalf("expected exactly 1 -l version completion line, got %d:\n%s", got, out)
	}
	if !strings.Contains(out, "complete -c dot -n 'not __fish_seen_subcommand_from check config context doctor login privacy pull review secret status sync tool trust' -s V -l version -d ") {
		t.Fatalf("missing root-only -V/--version completion line:\n%s", out)
	}
}
