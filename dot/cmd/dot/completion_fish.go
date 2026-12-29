package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/dot/dot/internal/errs"
)

const (
	metaFishPathArgs            = "fish_path_args"
	metaFishPathFlags           = "fish_path_flags"
	metaAlwaysJSON              = "always_json"
	metaStopPrescanAtPositional = "stop_prescan_at_positional"
)

func fishMeta(pathArgs bool, pathFlags ...string) map[string]any { //allow:dynamic-map required by urfave/cli/v3 Command.Metadata field type
	m := make(map[string]any, 2) //allow:dynamic-map required by urfave/cli/v3 Command.Metadata field type
	if pathArgs {
		m[metaFishPathArgs] = true
	}
	if len(pathFlags) > 0 {
		set := make(map[string]bool, len(pathFlags))
		for _, name := range pathFlags {
			set[name] = true
		}
		m[metaFishPathFlags] = set
	}
	return m
}

func alwaysJSONMeta(pathArgs bool, pathFlags ...string) map[string]any { //allow:dynamic-map required by urfave/cli/v3 Command.Metadata field type
	m := fishMeta(pathArgs, pathFlags...)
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

func pathFlagsFor(cmd *cli.Command) map[string]bool {
	if cmd.Metadata == nil {
		return nil
	}
	m, _ := cmd.Metadata[metaFishPathFlags].(map[string]bool)
	return m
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
}

func fishFlagParts(f cli.Flag, pathFlags map[string]bool) (fishFlagInfo, bool) {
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
	info.isPath = pathFlags[info.long] || info.long == "config"
	return info, true
}

func formatFishFlagLine(condition string, f cli.Flag, pathFlags map[string]bool) (line, key string, ok bool) {
	info, valid := fishFlagParts(f, pathFlags)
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
	if info.isPath {
		b.WriteString(" -rF")
	} else if info.takesValue {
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

func commandNames(cmds []*cli.Command) []string {
	names := make([]string, 0, len(cmds))
	for _, c := range cmds {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	return names
}

func configureFishCompletionWithFlags(completionCmd *cli.Command, flags *runFlags) {
	prevBefore := completionCmd.Before
	completionCmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if flags != nil && flags.explicitConfig {
			return ctx, errs.NewUsage("flag --config is not supported by completion")
		}
		if prevBefore != nil {
			return prevBefore(ctx, c)
		}
		return ctx, nil
	}
	for _, sub := range completionCmd.Commands {
		if sub.Name != "fish" {
			continue
		}
		sub.Action = func(_ context.Context, c *cli.Command) error {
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

type fishTreeIndex struct {
	nameCounts map[string]int
	ancestors  map[string][][]string
	pathChains [][]string
}

func indexFishTree(root *cli.Command) fishTreeIndex {
	idx := fishTreeIndex{
		nameCounts: make(map[string]int),
		ancestors:  make(map[string][][]string),
	}
	var walk func(cmd *cli.Command, chain []string, ancestorHasPath bool)
	walk = func(cmd *cli.Command, chain []string, ancestorHasPath bool) {
		for _, child := range visibleSubcommands(cmd.Commands) {
			next := append(slices.Clone(chain), child.Name)
			idx.nameCounts[child.Name]++
			idx.ancestors[child.Name] = append(idx.ancestors[child.Name], slices.Clone(chain))
			childHasPath := hasPathArgs(child)
			if childHasPath && !ancestorHasPath {
				idx.pathChains = append(idx.pathChains, next)
			}
			walk(child, next, ancestorHasPath || childHasPath)
		}
	}
	walk(root, nil, false)
	return idx
}

func fishSeenCondition(chain []string, idx fishTreeIndex) string {
	var b strings.Builder
	for i, name := range chain {
		if i > 0 {
			b.WriteString("; and ")
		}
		b.WriteString("__fish_seen_subcommand_from ")
		b.WriteString(name)
	}
	if len(chain) == 1 && idx.nameCounts[chain[0]] > 1 {
		seen := make(map[string]bool)
		for _, otherChain := range idx.ancestors[chain[0]] {
			if len(otherChain) > 0 && !seen[otherChain[0]] {
				seen[otherChain[0]] = true
				b.WriteString("; and not __fish_seen_subcommand_from ")
				b.WriteString(otherChain[0])
			}
		}
	}
	return b.String()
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

func writeCommandCompletions(b *strings.Builder, cmd *cli.Command, ancestors []string, inheritedFlags, globalFlags map[string]bool, idx fishTreeIndex) {
	chain := append(slices.Clone(ancestors), cmd.Name)
	seenCond := fishSeenCondition(chain, idx)
	children := visibleSubcommands(cmd.Commands)
	childCond := ""
	if len(children) > 0 {
		childCond = fmt.Sprintf("%s; and not __fish_seen_subcommand_from %s", seenCond, strings.Join(commandNames(children), " "))
	}
	parentFlags := make(map[string]bool, len(inheritedFlags)+len(cmd.Flags))
	maps.Copy(parentFlags, inheritedFlags)
	cmdPathFlags := pathFlagsFor(cmd)
	for _, f := range cmd.Flags {
		cond := seenCond
		localOnly := len(children) > 0 && isLocalFlag(f)
		if localOnly {
			cond = childCond
		}
		line, key, ok := formatFishFlagLine(cond, f, cmdPathFlags)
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
		writeCommandCompletions(b, child, chain, parentFlags, globalFlags, idx)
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
	noTopCond := "not __fish_seen_subcommand_from " + strings.Join(commandNames(topCmds), " ")
	rootPathFlags := pathFlagsFor(root)
	globalFlags := map[string]bool{"help": true}
	b.WriteString("complete -c dot -s h -l help -d 'show help'\n")

	for _, f := range root.Flags {
		line, key, ok := formatFishFlagLine("", f, rootPathFlags)
		if !ok || key == "help" {
			continue
		}
		if !isLocalFlag(f) {
			globalFlags[key] = true
			b.WriteString(line + "\n")
			continue
		}
		// Root-only flags such as -V/--version apply only before any subcommand.
		if line, _, ok := formatFishFlagLine(noTopCond, f, rootPathFlags); ok {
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
