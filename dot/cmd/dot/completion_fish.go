package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

const (
	metaFishPathArgs            = "fish_path_args"
	metaAlwaysJSON              = "always_json"
	metaStopPrescanAtPositional = "stop_prescan_at_positional"
)

var fishFlagChoices = map[string]string{
	"color":   "auto always never",
	"tier":    "auto lean standard",
	"mode":    "code factcheck",
	"fail-on": "block revise",
	"harness": "agy pi copilot",
	"only":    "auth secrets sync systemd docker resources tools install agents",
}

func fishMeta(pathArgs bool) map[string]any {
	m := make(map[string]any, 1)
	if pathArgs {
		m[metaFishPathArgs] = true
	}
	return m
}

func alwaysJSONMeta(pathArgs bool) map[string]any {
	m := fishMeta(pathArgs)
	m[metaAlwaysJSON] = true
	return m
}

func hasPathArgs(cmd *cli.Command) bool {
	if cmd.Metadata == nil {
		return false
	}
	v, _ := cmd.Metadata[metaFishPathArgs].(bool)
	return v
}

func escapeFishSingleQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return s
}

type fishFlagInfo struct {
	short      string
	long       string
	usage      string
	takesValue bool
	isPath     bool
	choices    string
}

func fishFlagParts(f cli.Flag) (fishFlagInfo, bool) {
	names := f.Names()
	if len(names) == 0 {
		return fishFlagInfo{}, false
	}
	var info fishFlagInfo
	for _, n := range names {
		if len(n) == 1 && info.short == "" {
			info.short = n
		} else if len(n) > 1 && info.long == "" {
			info.long = n
		}
	}
	if doc, isDoc := f.(cli.DocGenerationFlag); isDoc {
		info.usage = strings.TrimSpace(doc.GetUsage())
		info.takesValue = doc.TakesValue()
	}
	if sf, ok := f.(*cli.StringFlag); ok && sf.TakesFile {
		info.isPath = true
	}
	if choices, ok := fishFlagChoices[info.long]; ok {
		info.choices = choices
	}
	return info, true
}

func formatFishFlagLine(condition string, f cli.Flag) (line, key string, ok bool) {
	info, valid := fishFlagParts(f)
	if !valid {
		return "", "", false
	}
	key = info.long
	if key == "" {
		key = info.short
	}
	var b strings.Builder
	b.WriteString("complete -c dot")
	if condition != "" {
		fmt.Fprintf(&b, " -n '%s'", condition)
	}
	if info.short != "" {
		fmt.Fprintf(&b, " -s %s", info.short)
	}
	if info.long != "" {
		fmt.Fprintf(&b, " -l %s", info.long)
	}
	switch {
	case info.isPath:
		b.WriteString(" -rF")
	case info.choices != "":
		fmt.Fprintf(&b, " -x -a '%s'", info.choices)
	case info.takesValue:
		b.WriteString(" -r")
	}
	if info.usage != "" {
		fmt.Fprintf(&b, " -d '%s'", escapeFishSingleQuote(info.usage))
	}
	return b.String(), key, true
}

func visibleSubcommands(cmds []*cli.Command) []*cli.Command {
	var out []*cli.Command
	for _, c := range cmds {
		if c.Hidden || c.Name == "help" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func commandAllTokens(cmd *cli.Command) []string {
	out := make([]string, 0, 1+len(cmd.Aliases))
	out = append(out, cmd.Name)
	out = append(out, cmd.Aliases...)
	return out
}

func commandNamesAndAliases(cmds []*cli.Command) []string {
	names := make([]string, 0, len(cmds))
	for _, c := range cmds {
		names = append(names, commandAllTokens(c)...)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func configureFishCompletion(completionCmd *cli.Command, capture func(*cli.Command) error) {
	attachFlagCapture(completionCmd, capture)
	for _, sub := range completionCmd.Commands {
		if sub.Name != "fish" {
			continue
		}
		sub.Action = func(_ context.Context, c *cli.Command) error {
			if err := noArgs(c, ""); err != nil {
				return err
			}
			if _, err := io.WriteString(c.Root().Writer, renderFishCompletion(c.Root())); err != nil {
				return cli.Exit(err, 1)
			}
			return nil
		}
		return
	}
}

func isLocalFlag(f cli.Flag) bool {
	lf, ok := f.(cli.LocalFlag)
	return ok && lf.IsLocal()
}

type fishChainStep struct {
	tokens []string
}

func (s fishChainStep) primary() string { return s.tokens[0] }

func (s fishChainStep) seenExpr() string {
	return "__fish_seen_subcommand_from " + strings.Join(s.tokens, " ")
}

type fishTreeIndex struct {
	nameCounts        map[string]int
	ancestors         map[string][][]string
	pathChains        [][]string
	passThroughChains [][]fishChainStep
}

func indexFishTree(root *cli.Command) fishTreeIndex {
	idx := fishTreeIndex{
		nameCounts: make(map[string]int),
		ancestors:  make(map[string][][]string),
	}
	var walk func(cmd *cli.Command, chain []string, steps []fishChainStep, ancestorHasPath bool)
	walk = func(cmd *cli.Command, chain []string, steps []fishChainStep, ancestorHasPath bool) {
		for _, child := range visibleSubcommands(cmd.Commands) {
			next := append(slices.Clone(chain), child.Name)
			nextSteps := append(slices.Clone(steps), fishChainStep{tokens: commandAllTokens(child)})
			for _, tok := range commandAllTokens(child) {
				idx.nameCounts[tok]++
				idx.ancestors[tok] = append(idx.ancestors[tok], slices.Clone(chain))
			}
			childHasPath := hasPathArgs(child)
			if childHasPath && !ancestorHasPath {
				idx.pathChains = append(idx.pathChains, next)
			}
			if child.SkipFlagParsing {
				idx.passThroughChains = append(idx.passThroughChains, nextSteps)
			}
			walk(child, next, nextSteps, ancestorHasPath || childHasPath)
		}
	}
	walk(root, nil, nil, false)
	return idx
}

func fishSeenCondition(steps []fishChainStep, idx fishTreeIndex) string {
	var b strings.Builder
	for i, step := range steps {
		if i > 0 {
			b.WriteString("; and ")
		}
		b.WriteString(step.seenExpr())
	}
	if len(steps) == 1 && idx.nameCounts[steps[0].primary()] > 1 {
		seen := make(map[string]bool)
		for _, otherChain := range idx.ancestors[steps[0].primary()] {
			if len(otherChain) > 0 && !seen[otherChain[0]] {
				seen[otherChain[0]] = true
				b.WriteString("; and not __fish_seen_subcommand_from ")
				b.WriteString(otherChain[0])
			}
		}
	}
	return b.String()
}

func fishNotPassThroughCondition(idx fishTreeIndex) string {
	if len(idx.passThroughChains) == 0 {
		return ""
	}
	var single []string
	var multi [][]fishChainStep
	for _, chain := range idx.passThroughChains {
		if len(chain) == 1 {
			single = append(single, chain[0].tokens...)
		} else {
			multi = append(multi, chain)
		}
	}
	slices.Sort(single)
	single = slices.Compact(single)
	parts := make([]string, 0, 1+len(multi))
	if len(single) > 0 {
		parts = append(parts, "not __fish_seen_subcommand_from "+strings.Join(single, " "))
	}
	for _, chain := range multi {
		checks := make([]string, len(chain))
		for i, step := range chain {
			checks[i] = step.seenExpr()
		}
		parts = append(parts, "not begin; "+strings.Join(checks, "; and ")+"; end")
	}
	return strings.Join(parts, "; and ")
}

func fishNoPathCondition(idx fishTreeIndex) string {
	var simple []string
	var collided [][]string
	for _, chain := range idx.pathChains {
		leaf := chain[len(chain)-1]
		if idx.nameCounts[leaf] == 1 {
			simple = append(simple, leaf)
		} else {
			collided = append(collided, chain)
		}
	}
	slices.Sort(simple)
	parts := make([]string, 0, 1+len(collided))
	if len(simple) > 0 {
		parts = append(parts, "not __fish_seen_subcommand_from "+strings.Join(simple, " "))
	}
	for _, chain := range collided {
		checks := make([]string, len(chain))
		for i, name := range chain {
			checks[i] = "__fish_seen_subcommand_from " + name
		}
		parts = append(parts, "not begin; "+strings.Join(checks, "; and ")+"; end")
	}
	return strings.Join(parts, "; and ")
}

func writeCommandCompletions(b *strings.Builder, cmd *cli.Command, ancestorSteps []fishChainStep, inheritedFlags, globalFlags map[string]bool, idx fishTreeIndex) {
	steps := append(slices.Clone(ancestorSteps), fishChainStep{tokens: commandAllTokens(cmd)})
	seenCond := fishSeenCondition(steps, idx)
	children := visibleSubcommands(cmd.Commands)
	childCond := ""
	if len(children) > 0 {
		childCond = fmt.Sprintf("%s; and not __fish_seen_subcommand_from %s", seenCond, strings.Join(commandNamesAndAliases(children), " "))
	}
	// If a path-accepting parent has non-path children (e.g. trust list/prune), suppress file completions under those children.
	if hasPathArgs(cmd) && len(children) > 0 {
		var nonPath []string
		for _, child := range children {
			if !hasPathArgs(child) {
				nonPath = append(nonPath, commandAllTokens(child)...)
			}
		}
		slices.Sort(nonPath)
		if len(nonPath) > 0 {
			fmt.Fprintf(b, "complete -c dot -f -n '%s; and __fish_seen_subcommand_from %s'\n", seenCond, strings.Join(nonPath, " "))
		}
	}
	parentFlags := make(map[string]bool, len(inheritedFlags)+len(cmd.Flags))
	maps.Copy(parentFlags, inheritedFlags)
	for _, f := range cmd.Flags {
		cond := seenCond
		localOnly := len(children) > 0 && isLocalFlag(f)
		if localOnly {
			cond = childCond
		}
		line, key, ok := formatFishFlagLine(cond, f)
		if !ok || globalFlags[key] || inheritedFlags[key] {
			continue
		}
		if !localOnly {
			parentFlags[key] = true
		}
		b.WriteString(line + "\n")
	}

	if len(children) == 0 {
		return
	}
	subNoFiles := " -f"
	if hasPathArgs(cmd) {
		subNoFiles = ""
	}
	for _, child := range children {
		fmt.Fprintf(b, "complete -c dot%s -n '%s' -a %s -d '%s'\n", subNoFiles, childCond, child.Name, escapeFishSingleQuote(strings.TrimSpace(child.Usage)))
		writeCommandCompletions(b, child, steps, parentFlags, globalFlags, idx)
	}
}

func renderFishCompletion(root *cli.Command) string {
	idx := indexFishTree(root)
	var b strings.Builder
	b.WriteString("# Generated by dot completion fish\n")
	b.WriteString("complete -c dot -e\n")
	if len(idx.pathChains) > 0 {
		fmt.Fprintf(&b, "complete -c dot -f -n '%s'\n", fishNoPathCondition(idx))
	}

	topCmds := visibleSubcommands(root.Commands)
	noTopCond := "not __fish_seen_subcommand_from " + strings.Join(commandNamesAndAliases(topCmds), " ")
	globalCond := fishNotPassThroughCondition(idx)
	globalFlags := map[string]bool{"help": true}
	if globalCond != "" {
		fmt.Fprintf(&b, "complete -c dot -n '%s' -s h -l help -d 'show help'\n", globalCond)
	} else {
		b.WriteString("complete -c dot -s h -l help -d 'show help'\n")
	}

	for _, f := range root.Flags {
		line, key, ok := formatFishFlagLine(globalCond, f)
		if !ok || key == "help" {
			continue
		}
		if !isLocalFlag(f) {
			globalFlags[key] = true
			b.WriteString(line + "\n")
			continue
		}
		// Root-only flags such as -V/--version apply only before any subcommand.
		if line, _, ok := formatFishFlagLine(noTopCond, f); ok {
			b.WriteString(line + "\n")
		}
	}

	for _, cmd := range topCmds {
		fmt.Fprintf(&b, "complete -c dot -f -n '%s' -a %s -d '%s'\n", noTopCond, cmd.Name, escapeFishSingleQuote(strings.TrimSpace(cmd.Usage)))
	}
	for _, cmd := range topCmds {
		writeCommandCompletions(&b, cmd, nil, nil, globalFlags, idx)
	}
	return b.String()
}
