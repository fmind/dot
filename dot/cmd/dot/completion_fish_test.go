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
		"complete -c dot -f -n 'not __fish_seen_subcommand_from bundle chat-body check-estimate check-svg diff docs-text draft drive-upload gallery pages privacy pull record repo skill status tco trust; and not begin; __fish_seen_subcommand_from tool; and __fish_seen_subcommand_from html; and __fish_seen_subcommand_from check; end'",
		"complete -c dot -s c -l config -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s p -l project -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l source -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l check -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -l details -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s q -l quiet -d ",
		"complete -c dot -n '__fish_seen_subcommand_from context' -s j -l json -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from tool; and not __fish_seen_subcommand_from diff repo skill' -a skill -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from tool; and not __fish_seen_subcommand_from diff repo skill' -a diff -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from check; and not __fish_seen_subcommand_from tool; and not __fish_seen_subcommand_from diff repo skill' -a repo -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a gcp -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a github -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from login; and not __fish_seen_subcommand_from gcp github workspace' -a workspace -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login; and __fish_seen_subcommand_from github' -l grant -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login; and __fish_seen_subcommand_from workspace' -l grant -r -d ",
		"complete -c dot -n '__fish_seen_subcommand_from login' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from pull' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from sync' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from trust' -s j -l json -d ",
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
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and not __fish_seen_subcommand_from diagrams finops github gws html mail mise proposal' -a diagrams -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mise; and not __fish_seen_subcommand_from audit upgrade' -a audit -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mise; and not __fish_seen_subcommand_from audit upgrade' -a upgrade -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mise; and __fish_seen_subcommand_from upgrade' -l dir -rF -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from github; and not __fish_seen_subcommand_from baseline verify-release' -a verify-release -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from gws; and not __fish_seen_subcommand_from chat-body docs-text drive-upload pages' -a drive-upload -d ",
		"complete -c dot -f -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from html; and not __fish_seen_subcommand_from bundle check' -a bundle -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from html; and __fish_seen_subcommand_from bundle' -s o -l output -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from html; and __fish_seen_subcommand_from bundle' -l scan -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from mail; and __fish_seen_subcommand_from draft' -s a -l attach -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from tool; and __fish_seen_subcommand_from diagrams; and __fish_seen_subcommand_from check-svg' -l render -rF -d ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, want := range []string{
		"complete -c dot -n '__fish_seen_subcommand_from secret' -l check -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret' -l delete -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret' -l list -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret' -l set -d ",
		"complete -c dot -n '__fish_seen_subcommand_from secret' -s j -l json -d ",
		"complete -c dot -n '__fish_seen_subcommand_from doctor' -l details -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l extract -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l schema -rF -d ",
		"complete -c dot -n '__fish_seen_subcommand_from review' -l effort -r -d ",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	for _, hidden := range []string{" -a completion -d ", " -a help -d ", "needs-attention"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("hidden command or retired flag %q leaked into completions:\n%s", hidden, out)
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
