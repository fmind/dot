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

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/fsx"
)

var (
	allowedShellKeys = []string{"target", "mode", "os", "blocks"}
	allowedBlockKeys = []string{"name", "position", "body"}
)

type shellBlock struct {
	Name     string `yaml:"name"`
	Position string `yaml:"position"`
	Body     string `yaml:"body"`
}

type shellEntry struct {
	Target string       `yaml:"target"`
	Mode   string       `yaml:"mode"`
	OS     string       `yaml:"os"`
	Blocks []shellBlock `yaml:"blocks"`
}

func loadShellSpecs(specPath string) ([]shellEntry, error) {
	data, err := fsx.ReadRootFile(filepath.Dir(specPath), filepath.Base(specPath))
	if err != nil {
		return nil, fmt.Errorf("%s: invalid shell spec YAML: %w", specPath, err)
	}
	seq, ok, err := config.DecodeSingleYAMLDocument(data, specPath)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid shell spec YAML: %w", specPath, err)
	}
	if !ok || seq.Kind != yaml.SequenceNode {
		return nil, errors.New(specPath + ": shell spec must be a YAML list")
	}
	entries := make([]shellEntry, 0, len(seq.Content))
	for _, node := range seq.Content {
		entry, err := decodeShellEntry(specPath, node)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func decodeShellEntry(specPath string, node *yaml.Node) (shellEntry, error) {
	if node.Kind != yaml.MappingNode {
		return shellEntry{}, errors.New(specPath + ": each shell spec entry must be a mapping")
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		k := node.Content[i].Value
		if !slices.Contains(allowedShellKeys, k) {
			return shellEntry{}, errors.New(specPath + ": unknown shell spec keys: " + k)
		}
	}
	var entry shellEntry
	if err := node.Decode(&entry); err != nil {
		return shellEntry{}, fmt.Errorf("%s: invalid shell spec entry: %w", specPath, err)
	}
	if entry.Target == "" {
		return shellEntry{}, errors.New(specPath + ": shell target must be a string")
	}
	if entry.OS != "" && entry.OS != "linux" && entry.OS != "darwin" {
		return shellEntry{}, fmt.Errorf("%s: unsupported os filter %q", specPath, entry.OS)
	}
	if entry.Mode != "" && !modeRe.MatchString(entry.Mode) {
		return shellEntry{}, errors.New(specPath + ": mode must be an octal string like '0644'")
	}
	if len(entry.Blocks) == 0 {
		return shellEntry{}, errors.New(specPath + ": blocks must be a non-empty list")
	}
	if err := validateBlockNodes(specPath, node); err != nil {
		return shellEntry{}, err
	}
	if err := validateShellBlocks(specPath, entry.Blocks); err != nil {
		return shellEntry{}, err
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
			}
		}
	}
	return nil
}

func validateShellBlocks(specPath string, blocks []shellBlock) error {
	for _, b := range blocks {
		if strings.TrimSpace(b.Name) == "" || strings.ContainsAny(b.Name, "\r\n") {
			return errors.New(specPath + ": block name must be a single non-empty line")
		}
		if b.Position != "top" && b.Position != "bottom" {
			return fmt.Errorf("%s: block position must be 'top' or 'bottom', got %q", specPath, b.Position)
		}
		if strings.TrimSpace(b.Body) == "" {
			return errors.New(specPath + ": block body must be a non-empty string")
		}
	}
	return nil
}

func applyManagedBlock(text, name, body, position string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	begin := "# chezmoi: " + name
	end := "# chezmoi: end " + name
	block := begin + "\n" + strings.TrimSuffix(body, "\n") + "\n" + end
	spanRe := regexp.MustCompile(`(?ms)^` + regexp.QuoteMeta(begin) + `\n.*?^` + regexp.QuoteMeta(end) + `$`)
	if spanRe.MatchString(text) {
		return spanRe.ReplaceAllStringFunc(text, func(string) string { return block })
	}
	beginRe := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(begin) + `$`)
	if beginRe.MatchString(text) {
		return text
	}
	if strings.TrimSpace(text) == "" {
		return block + "\n"
	}
	if position == "top" {
		return block + "\n\n" + text
	}
	return text + "\n" + block + "\n"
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

func syncOneShellEntry(specPath string, entry shellEntry, home, activeOS string, write, wantDiff bool) (Result, error) {
	specID := filepath.Base(specPath) + ":" + entry.Target
	target, err := resolveHomeRel(entry.Target, home, specPath)
	if err != nil {
		return Result{}, err
	}
	if entry.OS != "" && entry.OS != activeOS {
		return Result{Spec: specID, Target: target, Status: "skipped", Reason: entry.OS + " only"}, nil
	}
	if err := fsx.RejectSymlinkPath(filepath.Dir(target), home, "shell config directory"); err != nil {
		return Result{}, err
	}
	info, exists, err := fsx.LstatRegular(target, "shell config file")
	if err != nil {
		return Result{}, err
	}
	existing := ""
	if exists {
		existing, err = readRegularUTF8(target, "shell config file")
		if err != nil {
			return Result{}, err
		}
	}
	rendered := existing
	for _, b := range entry.Blocks {
		rendered = applyManagedBlock(rendered, b.Name, b.Body, b.Position)
	}
	targetMode, explicitMode, hasExplicit, err := resolveShellMode(entry.Mode, exists, info)
	if err != nil {
		return Result{}, err
	}
	label := displayTargetLabel(target, home)
	if exists && rendered == existing {
		return reconcileShellMode(specID, target, label, info.Mode().Perm(), explicitMode, hasExplicit, write)
	}
	diffText := ""
	if wantDiff {
		diffText = UnifiedDiff(existing, rendered, "a/"+label, "b/"+label)
	}
	if write {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { //nolint:gosec // G301: home/parent shell dirs
			return Result{}, err
		}
		if err := fsx.WriteAtomicFile(target, []byte(rendered), targetMode); err != nil {
			return Result{}, fmt.Errorf("failed to write shell config file %s: %w", target, err)
		}
	}
	return Result{Spec: specID, Target: target, Status: "changed", Diff: diffText}, nil
}

func reconcileShellMode(specID, target, label string, curMode, explicitMode os.FileMode, hasExplicit, write bool) (Result, error) {
	if !hasExplicit || curMode == explicitMode {
		return Result{Spec: specID, Target: target, Status: "ok"}, nil
	}
	note := fmt.Sprintf("mode %04o -> %04o", curMode, explicitMode)
	if write {
		if msg := fsx.RepairRegularFile(target, curMode, explicitMode); msg != "" {
			return Result{}, errors.New(msg + ": " + target)
		}
	}
	return Result{Spec: specID, Target: target, Status: "changed", Reason: note, Diff: "# " + label + ": " + note + "\n"}, nil
}
