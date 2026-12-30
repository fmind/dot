package configsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/yamlx"
)

var (
	allowedShellKeys = []string{"target", "mode", "os", "blocks"}
	allowedBlockKeys = []string{"name", "position", "body"}
)

// ShellBlock represents one managed shell block inside a target file spec.
type ShellBlock struct {
	Name     string `yaml:"name"`
	Position string `yaml:"position"`
	Body     string `yaml:"body"`
}

// ShellEntry represents one target file entry parsed from configs/shell.yaml.
type ShellEntry struct {
	Target string       `yaml:"target"`
	Mode   string       `yaml:"mode"`
	OS     string       `yaml:"os"`
	Blocks []ShellBlock `yaml:"blocks"`
}

// LoadShellSpecs loads and strictly validates managed shell block definitions from specPath.
func LoadShellSpecs(specPath string) ([]ShellEntry, error) {
	data, err := readSpecFileBounded(specPath)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid shell spec YAML: %w", specPath, err)
	}
	seq, ok, err := yamlx.DecodeSingleDocument(data, specPath)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid shell spec YAML: %w", specPath, err)
	}
	if !ok || seq.Kind != yaml.SequenceNode {
		return nil, errors.New(specPath + ": shell spec must be a YAML list")
	}
	entries := make([]ShellEntry, 0, len(seq.Content))
	for _, node := range seq.Content {
		entry, err := decodeShellEntry(specPath, node)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func requireStringTag(specPath, field string, n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return fmt.Errorf("%s: %s must be a string", specPath, field)
	}
	return nil
}

func decodeShellEntry(specPath string, node *yaml.Node) (ShellEntry, error) {
	if node.Kind != yaml.MappingNode {
		return ShellEntry{}, errors.New(specPath + ": each shell spec entry must be a mapping")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k := node.Content[i].Value
		if !slices.Contains(allowedShellKeys, k) {
			return ShellEntry{}, errors.New(specPath + ": unknown shell spec keys: " + k)
		}
		if k == "target" || k == "mode" || k == "os" {
			if err := requireStringTag(specPath, k, node.Content[i+1]); err != nil {
				return ShellEntry{}, err
			}
		}
	}
	var entry ShellEntry
	if err := node.Decode(&entry); err != nil {
		return ShellEntry{}, fmt.Errorf("%s: invalid shell spec entry: %w", specPath, err)
	}
	if entry.Target == "" {
		return ShellEntry{}, errors.New(specPath + ": shell target must be a string")
	}
	if entry.OS != "" && entry.OS != "linux" && entry.OS != "darwin" {
		return ShellEntry{}, fmt.Errorf("%s: unsupported os filter %q", specPath, entry.OS)
	}
	if entry.Mode != "" && !modeRe.MatchString(entry.Mode) {
		return ShellEntry{}, errors.New(specPath + ": mode must be an octal string like '0644'")
	}
	if len(entry.Blocks) == 0 {
		return ShellEntry{}, errors.New(specPath + ": blocks must be a non-empty list")
	}
	if err := validateBlockNodes(specPath, node); err != nil {
		return ShellEntry{}, err
	}
	if err := validateShellBlocks(specPath, entry.Blocks); err != nil {
		return ShellEntry{}, err
	}
	return entry, nil
}

func validateBlockNodes(specPath string, node *yaml.Node) error {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value != "blocks" || node.Content[i+1].Kind != yaml.SequenceNode {
			continue
		}
		for _, bn := range node.Content[i+1].Content {
			if bn.Kind != yaml.MappingNode {
				return errors.New(specPath + ": each block must be a mapping")
			}
			for j := 0; j+1 < len(bn.Content); j += 2 {
				bk := bn.Content[j].Value
				if !slices.Contains(allowedBlockKeys, bk) {
					return errors.New(specPath + ": unknown block keys: " + bk)
				}
				if err := requireStringTag(specPath, bk, bn.Content[j+1]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateShellBlocks(specPath string, blocks []ShellBlock) error {
	seen := make(map[string]struct{}, len(blocks))
	for _, b := range blocks {
		if strings.TrimSpace(b.Name) == "" || strings.ContainsAny(b.Name, "\r\n") {
			return errors.New(specPath + ": block name must be a single non-empty line")
		}
		if _, dup := seen[b.Name]; dup {
			return fmt.Errorf("%s: duplicate block name %q", specPath, b.Name)
		}
		seen[b.Name] = struct{}{}
		if b.Position != "top" && b.Position != "bottom" {
			return fmt.Errorf("%s: block position must be 'top' or 'bottom', got %q", specPath, b.Position)
		}
		if strings.TrimSpace(b.Body) == "" {
			return errors.New(specPath + ": block body must be a non-empty string")
		}
		if strings.Contains(b.Body, "# chezmoi: "+b.Name) || strings.Contains(b.Body, "# chezmoi: end "+b.Name) {
			return fmt.Errorf("%s: block %q body must not contain its own chezmoi marker", specPath, b.Name)
		}
	}
	return nil
}

func applyManagedBlock(text, name, body, position string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	begin := "# chezmoi: " + name
	end := "# chezmoi: end " + name
	block := begin + "\n" + strings.TrimSuffix(body, "\n") + "\n" + end
	spanRe := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(begin) + `\n.*?^` + regexp.QuoteMeta(end) + `$`)
	beginRe := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(begin) + `$`)
	endRe := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(end) + `$`)
	beginCount := len(beginRe.FindAllStringIndex(text, -1))
	endCount := len(endRe.FindAllStringIndex(text, -1))
	spanCount := len(spanRe.FindAllStringIndex(text, -1))
	if beginCount > spanCount {
		return "", fmt.Errorf("unclosed managed shell block %q: missing %q", name, end)
	}
	if endCount > spanCount {
		return "", fmt.Errorf("orphan end marker for managed shell block %q: found %q without %q", name, end, begin)
	}
	if spanCount > 1 {
		return "", fmt.Errorf("duplicate managed shell block %q (%d occurrences)", name, spanCount)
	}
	if spanCount > 0 {
		return spanRe.ReplaceAllStringFunc(text, func(string) string { return block }), nil
	}
	if strings.TrimSpace(text) == "" {
		return block + "\n", nil
	}
	if position == "top" {
		return block + "\n\n" + text, nil
	}
	return text + "\n" + block + "\n", nil
}

func resolveShellMode(specMode string, exists bool, info os.FileInfo) (targetMode, explicitMode os.FileMode, hasExplicit bool, err error) {
	if specMode != "" {
		m, parseErr := strconv.ParseUint(specMode, 8, 32)
		if parseErr != nil {
			return 0, 0, false, parseErr
		}
		explicitMode = os.FileMode(m)
		return explicitMode, explicitMode, true, nil
	}
	if exists {
		return info.Mode().Perm(), 0, false, nil
	}
	return 0o644, 0, false, nil
}

func planOneShellEntry(specPath string, entry ShellEntry, home, activeOS string, wantDiff bool) (Result, plannedWrite, error) {
	specID := filepath.Base(specPath) + ":" + entry.Target
	target, err := resolveHomeRel(entry.Target, home, specPath)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	if entry.OS != "" && entry.OS != activeOS {
		return Result{Spec: specID, Target: target, Status: "skipped", Reason: entry.OS + " only"}, plannedWrite{}, nil
	}
	if err := fsx.RejectSymlinkPath(filepath.Dir(target), home, "shell config directory"); err != nil {
		return Result{}, plannedWrite{}, err
	}
	info, exists, err := fsx.LstatRegular(target, "shell config file")
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	existing := ""
	if exists {
		existing, err = readRegularUTF8(target, "shell config file")
		if err != nil {
			return Result{}, plannedWrite{}, err
		}
	}
	rendered := existing
	label := displayTargetLabel(target, home)
	for _, b := range entry.Blocks {
		var applyErr error
		rendered, applyErr = applyManagedBlock(rendered, b.Name, b.Body, b.Position)
		if applyErr != nil {
			return Result{}, plannedWrite{}, fmt.Errorf("%s: %w", label, applyErr)
		}
	}
	targetMode, explicitMode, hasExplicit, err := resolveShellMode(entry.Mode, exists, info)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	if exists && rendered == existing {
		if !hasExplicit {
			return Result{Spec: specID, Target: target, Status: "ok"}, plannedWrite{}, nil
		}
		res, pw := planModeRepair(specID, target, label, info.Mode().Perm(), explicitMode, wantDiff)
		return res, pw, nil
	}
	diffText := ""
	if wantDiff {
		diffText = UnifiedDiff(existing, rendered, "a/"+label, "b/"+label)
	}
	pw := plannedWrite{
		specID:       specID,
		target:       target,
		label:        label,
		rendered:     rendered,
		mode:         targetMode,
		writeContent: true,
	}
	return Result{Spec: specID, Target: target, Status: "changed", Diff: diffText}, pw, nil
}
