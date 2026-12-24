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
	metaFishPathArgs  = "fish_path_args"
	metaFishPathFlags = "fish_path_flags"
)

func fishMeta(pathArgs bool, pathFlags ...string) map[string]any {
	m := make(map[string]any, 2)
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

func fishFlagParts(f cli.Flag, pathFlags map[string]bool) (short, long, usage string, takesValue, isPath, ok bool) {
	names := f.Names()
	if len(names) == 0 {
		return "", "", "", false, false, false
	}
	for _, n := range names {
		if len(n) == 1 && short == "" {
			short = n
		} else if len(n) > 1 && long == "" {
			long = n
		}
	}
	if doc, isDoc := f.(cli.DocGenerationFlag); isDoc {
		usage = strings.TrimSpace(doc.GetUsage())
		takesValue = doc.TakesValue()
	}
	isPath = pathFlags[long]
	return short, long, usage, takesValue, isPath, true
}

func formatFishFlagLine(condition string, f cli.Flag, pathFlags map[string]bool) (line, key string, ok bool) {
	short, long, usage, takesValue, isPath, valid := fishFlagParts(f, pathFlags)
	if !valid {
		return "", "", false
	}
	key = long
	if key == "" {
		key = short
	}
	var b strings.Builder
	b.WriteString("complete -c dot")
	if condition != "" {
		fmt.Fprintf(&b, " -n '%s'", condition)
	}
	if short != "" {
		fmt.Fprintf(&b, " -s %s", short)
	}
	if long != "" {
		fmt.Fprintf(&b, " -l %s", long)
	}
	if isPath {
		b.WriteString(" -rF")
	} else if takesValue {
		b.WriteString(" -r")
	}
	if usage != "" {
		fmt.Fprintf(&b, " -d '%s'", escapeFishSingleQuote(usage))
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

func configureFishCompletion(completionCmd *cli.Command) {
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
	var walk func(cmd *cli.Command, chain []string)
	walk = func(cmd *cli.Command, chain []string) {
		for _, child := range visibleSubcommands(cmd.Commands) {
			next := append(slices.Clone(chain), child.Name)
			idx.nameCounts[child.Name]++
			idx.ancestors[child.Name] = append(idx.ancestors[child.Name], slices.Clone(chain))
			if hasPathArgs(child) {
				idx.pathChains = append(idx.pathChains, next)
			}
			walk(child, next)
		}
	}
	walk(root, nil)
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
	parts = append(parts, "not __fish_seen_subcommand_from "+strings.Join(simple, " "))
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
	for _, child := range children {
		fmt.Fprintf(b, "complete -c dot -f -n '%s' -a %s -d '%s'\n", childCond, child.Name, escapeFishSingleQuote(strings.TrimSpace(child.Usage)))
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
	globalFlags := make(map[string]bool)

	for _, f := range root.Flags {
		line, key, ok := formatFishFlagLine("", f, rootPathFlags)
		if !ok {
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
