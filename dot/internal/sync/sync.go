package sync

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/report"
	"github.com/fmind/dot/dot/internal/runner"
	"github.com/fmind/dot/dot/internal/state"
)

// Schema is the versioned JSON schema identifier for `dot sync --json`.
const Schema = "dot.sync/v1"

const (
	hostSkillLink   = ".gemini/config/skills"
	hostSkillTarget = "../../.agents/skills"
)

var (
	allowedSpecKeys  = []string{"target", "mode", "format", "os", "defaults", "managed", "remove"}
	allowedShellKeys = []string{"target", "mode", "os", "blocks"}
	allowedBlockKeys = []string{"name", "position", "body"}
	tokenRe          = regexp.MustCompile(`\$\{([^{}]+)\}`)
	modeRe           = regexp.MustCompile(`^0?[0-7]{3,4}$`)
)

// Options configures `dot sync`.
type Options struct {
	Source string
	Diff   bool
	Check  bool
	AsJSON bool
	Quiet  bool
}

// ConfigsOptions configures SyncConfigs directly for tests and internal callers.
type ConfigsOptions struct {
	Source string
	Home   string
	OSName string
	Write  bool
	Stderr io.Writer
	Runner runner.Runner
}

type syncJSONReport struct {
	Schema  string   `json:"schema"`
	Source  string   `json:"source"`
	Changed bool     `json:"changed"`
	Results []Result `json:"results"`
}

func currentOS() string {
	if runtime.GOOS == "darwin" {
		return "darwin"
	}
	return "linux"
}

func resolveHomeRel(raw, home, specPath string) (string, error) {
	if !strings.HasPrefix(raw, "~/") || len(raw) <= 2 {
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("%s: path must start with '~/': %q", specPath, raw))
	}
	rel := raw[2:]
	if filepath.IsAbs(rel) {
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("%s: path escapes home directory: %q", specPath, raw))
	}
	for part := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", errs.New(errs.CodeRuntime, fmt.Sprintf("%s: path escapes home directory: %q", specPath, raw))
		}
	}
	return filepath.Join(home, rel), nil
}

func expandValue(val any, home, specPath string) (any, error) {
	switch x := val.(type) {
	case string:
		var expandErr error
		out := tokenRe.ReplaceAllStringFunc(x, func(m string) string {
			if expandErr != nil {
				return m
			}
			expr := m[2 : len(m)-1]
			if rel, ok := strings.CutPrefix(expr, "path:"); ok {
				p, err := resolveHomeRel(rel, home, specPath)
				if err != nil {
					expandErr = err
					return m
				}
				return p
			}
			expandErr = errs.New(errs.CodeRuntime, fmt.Sprintf("%s: unknown placeholder ${%s}", specPath, expr))
			return m
		})
		return out, expandErr
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			v, err := expandValue(item, home, specPath)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case *JSONObject:
		out := NewJSONObject()
		for _, k := range x.Keys {
			v, err := expandValue(x.Values[k], home, specPath)
			if err != nil {
				return nil, err
			}
			out.Set(k, v)
		}
		return out, nil
	default:
		return val, nil
	}
}

func loadSpec(specPath string) (*JSONObject, error) {
	// #nosec G304 -- specPath comes from checkout configs/ directory.
	data, err := os.ReadFile(specPath)
	if err != nil {
		return nil, err
	}
	obj, err := ParseJSONObject(string(data), specPath, "json")
	if err != nil {
		return nil, err
	}
	var unknown []string
	for _, k := range obj.Keys {
		if !slices.Contains(allowedSpecKeys, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, errs.New(errs.CodeRuntime, specPath+": unknown spec keys: "+strings.Join(unknown, ", "))
	}
	if _, ok := obj.Values["target"].(string); !ok {
		return nil, errs.New(errs.CodeRuntime, specPath+": target must be a string")
	}
	if fmtVal, ok := obj.Get("format"); ok {
		fs, ok := fmtVal.(string)
		if !ok || (fs != "json" && fs != "jsonc") {
			return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: unsupported config format %v", specPath, fmtVal))
		}
	}
	if osVal, ok := obj.Get("os"); ok && osVal != nil {
		osStr, ok := osVal.(string)
		if !ok || (osStr != "linux" && osStr != "darwin") {
			return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: unsupported os filter %v", specPath, osVal))
		}
	}
	if modeVal, ok := obj.Get("mode"); ok {
		ms, ok := modeVal.(string)
		if !ok || !modeRe.MatchString(ms) {
			return nil, errs.New(errs.CodeRuntime, specPath+": mode must be an octal string like '0600'")
		}
	}
	for _, field := range []string{"defaults", "managed"} {
		if fv, ok := obj.Get(field); ok && fv != nil {
			if _, ok := fv.(*JSONObject); !ok {
				return nil, errs.New(errs.CodeRuntime, specPath+": "+field+" must be an object")
			}
		}
	}
	if rv, ok := obj.Get("remove"); ok && rv != nil {
		arr, ok := rv.([]any)
		if !ok {
			return nil, errs.New(errs.CodeRuntime, specPath+": remove must be a list of strings")
		}
		for _, item := range arr {
			if _, ok := item.(string); !ok {
				return nil, errs.New(errs.CodeRuntime, specPath+": remove must be a list of strings")
			}
		}
	}
	return obj, nil
}

func mergeLoadedSpec(specPath string, spec *JSONObject, existingText, home, osName string) (string, string, error) {
	if osVal, ok := spec.Get("os"); ok && osVal != nil {
		if reqOS, _ := osVal.(string); reqOS != osName {
			return "", "skipped-os", nil
		}
	}
	format := "json"
	if fv, ok := spec.GetValue("format").(string); ok {
		format = fv
	}
	rawTarget, _ := spec.GetValue("target").(string)
	target, err := resolveHomeRel(rawTarget, home, specPath)
	if err != nil {
		return "", "", err
	}
	current, err := ParseJSONObject(existingText, target, format)
	if err != nil {
		return "", "", err
	}
	defaults := NewJSONObject()
	if dv, ok := spec.GetValue("defaults").(*JSONObject); ok {
		exp, err := expandValue(dv, home, specPath)
		if err != nil {
			return "", "", err
		}
		if obj, ok := exp.(*JSONObject); ok {
			defaults = obj
		}
	}
	managed := NewJSONObject()
	if mv, ok := spec.GetValue("managed").(*JSONObject); ok {
		exp, err := expandValue(mv, home, specPath)
		if err != nil {
			return "", "", err
		}
		if obj, ok := exp.(*JSONObject); ok {
			managed = obj
		}
	}
	desired := DeepMerge(DeepMerge(defaults, current), managed)
	if rv, ok := spec.GetValue("remove").([]any); ok {
		for _, item := range rv {
			if k, ok := item.(string); ok {
				desired.Delete(k)
			}
		}
	}
	if strings.TrimSpace(existingText) != "" && Equal(current, desired) {
		return "", "ok", nil
	}
	return FormatJSONObject(desired), "changed", nil
}

// MergeSpec merges one JSON/JSONC spec against existingText; returns (rendered, status, err).
func MergeSpec(specPath, existingText, home, osName string) (string, string, error) {
	spec, err := loadSpec(specPath)
	if err != nil {
		return "", "", err
	}
	return mergeLoadedSpec(specPath, spec, existingText, home, osName)
}

func readRegularUTF8(p, label string) (string, error) {
	// #nosec G304 -- caller already checked LstatRegular.
	data, err := os.ReadFile(p)
	if err != nil {
		return "", errs.New(errs.CodeRuntime, fmt.Sprintf("failed to read %s %s: %v", label, p, err))
	}
	if !utf8.Valid(data) {
		return "", errs.New(errs.CodeRuntime, p+" is not valid UTF-8")
	}
	return string(data), nil
}

func ensurePrivateParents(dir, home string) error {
	if err := fsx.RejectSymlinkPath(dir, home, "config directory"); err != nil {
		return err
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return nil
	}
	var missing []string
	cur := dir
	for cur != home && cur != filepath.Dir(cur) {
		if _, err := os.Stat(cur); err == nil {
			break
		}
		missing = append(missing, cur)
		cur = filepath.Dir(cur)
	}
	for _, part := range slices.Backward(missing) {
		if err := os.Mkdir(part, 0o700); err != nil && !os.IsExist(err) {
			return err
		}
		if err := os.Chmod(part, 0o700); err != nil { // #nosec G302 -- private parent directory requires execute bit
			return err
		}
	}
	return nil
}

func displayTargetLabel(target, home string) string {
	if rel, err := filepath.Rel(home, target); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return target
}

func syncOneSpec(specPath, home, activeOS string, write bool) (Result, error) {
	spec, err := loadSpec(specPath)
	if err != nil {
		return Result{}, err
	}
	rawTarget, _ := spec.GetValue("target").(string)
	target, err := resolveHomeRel(rawTarget, home, specPath)
	if err != nil {
		return Result{}, err
	}
	modeStr := "0600"
	if ms, ok := spec.GetValue("mode").(string); ok {
		modeStr = ms
	}
	modeVal, err := strconv.ParseUint(modeStr, 8, 32)
	if err != nil {
		return Result{}, errs.New(errs.CodeRuntime, specPath+": invalid mode")
	}
	mode := os.FileMode(modeVal)
	if osVal, ok := spec.GetValue("os").(string); ok && osVal != activeOS {
		return Result{Spec: filepath.Base(specPath), Target: target, Status: "skipped", Reason: osVal + " only"}, nil
	}
	if err := fsx.RejectSymlinkPath(filepath.Dir(target), home, "config directory"); err != nil {
		return Result{}, err
	}
	info, exists, err := fsx.LstatRegular(target, "config file")
	if err != nil {
		return Result{}, err
	}
	existing := ""
	if exists {
		existing, err = readRegularUTF8(target, "config file")
		if err != nil {
			return Result{}, err
		}
	}
	rendered, status, err := mergeLoadedSpec(specPath, spec, existing, home, activeOS)
	if err != nil {
		return Result{}, err
	}
	label := displayTargetLabel(target, home)
	if status == "ok" {
		if !exists || info.Mode().Perm() == mode {
			return Result{Spec: filepath.Base(specPath), Target: target, Status: "ok"}, nil
		}
		note := fmt.Sprintf("mode %04o -> %04o", info.Mode().Perm(), mode)
		if write {
			if msg := fsx.RepairRegularFile(target, info.Mode().Perm(), mode); msg != "" {
				return Result{}, errs.New(errs.CodeRuntime, msg+": "+target)
			}
		}
		return Result{Spec: filepath.Base(specPath), Target: target, Status: "changed", Reason: note, Diff: "# " + label + ": " + note + "\n"}, nil
	}
	diffText := UnifiedDiff(existing, rendered, "a/"+label, "b/"+label)
	if write {
		if err := ensurePrivateParents(filepath.Dir(target), home); err != nil {
			return Result{}, err
		}
		if err := fsx.WriteAtomicFile(target, []byte(rendered), mode); err != nil {
			return Result{}, errs.New(errs.CodeRuntime, fmt.Sprintf("failed to write config file %s: %v", target, err))
		}
	}
	return Result{Spec: filepath.Base(specPath), Target: target, Status: "changed", Diff: diffText}, nil
}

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
	// #nosec G304 -- specPath is checkout configs/shell.yaml.
	data, err := os.ReadFile(specPath)
	if err != nil {
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: invalid shell spec YAML: %v", specPath, err))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: invalid shell spec YAML: %v", specPath, err))
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) == 0 || root.Content[0].Kind != yaml.SequenceNode {
		return nil, errs.New(errs.CodeRuntime, specPath+": shell spec must be a YAML list")
	}
	seq := root.Content[0]
	entries := make([]shellEntry, 0, len(seq.Content))
	for _, node := range seq.Content {
		if node.Kind != yaml.MappingNode {
			return nil, errs.New(errs.CodeRuntime, specPath+": each shell spec entry must be a mapping")
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i].Value
			if !slices.Contains(allowedShellKeys, k) {
				return nil, errs.New(errs.CodeRuntime, specPath+": unknown shell spec keys: "+k)
			}
		}
		var entry shellEntry
		if err := node.Decode(&entry); err != nil {
			return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: invalid shell spec entry: %v", specPath, err))
		}
		if entry.Target == "" {
			return nil, errs.New(errs.CodeRuntime, specPath+": shell target must be a string")
		}
		if entry.OS != "" && entry.OS != "linux" && entry.OS != "darwin" {
			return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: unsupported os filter %q", specPath, entry.OS))
		}
		if entry.Mode != "" && !modeRe.MatchString(entry.Mode) {
			return nil, errs.New(errs.CodeRuntime, specPath+": mode must be an octal string like '0644'")
		}
		if len(entry.Blocks) == 0 {
			return nil, errs.New(errs.CodeRuntime, specPath+": blocks must be a non-empty list")
		}
		// Validate block keys explicitly.
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == "blocks" && node.Content[i+1].Kind == yaml.SequenceNode {
				for _, bn := range node.Content[i+1].Content {
					if bn.Kind != yaml.MappingNode {
						return nil, errs.New(errs.CodeRuntime, specPath+": each block must be a mapping")
					}
					for j := 0; j+1 < len(bn.Content); j += 2 {
						bk := bn.Content[j].Value
						if !slices.Contains(allowedBlockKeys, bk) {
							return nil, errs.New(errs.CodeRuntime, specPath+": unknown block keys: "+bk)
						}
					}
				}
			}
		}
		for _, b := range entry.Blocks {
			if strings.TrimSpace(b.Name) == "" || strings.ContainsAny(b.Name, "\r\n") {
				return nil, errs.New(errs.CodeRuntime, specPath+": block name must be a single non-empty line")
			}
			if b.Position != "top" && b.Position != "bottom" {
				return nil, errs.New(errs.CodeRuntime, fmt.Sprintf("%s: block position must be 'top' or 'bottom', got %q", specPath, b.Position))
			}
			if strings.TrimSpace(b.Body) == "" {
				return nil, errs.New(errs.CodeRuntime, specPath+": block body must be a non-empty string")
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func applyManagedBlock(text, name, body, position string) string {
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

func syncOneShellEntry(specPath string, entry shellEntry, home, activeOS string, write bool) (Result, error) {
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
	var explicitMode os.FileMode
	hasExplicit := false
	if entry.Mode != "" {
		m, err := strconv.ParseUint(entry.Mode, 8, 32)
		if err != nil {
			return Result{}, err
		}
		explicitMode = os.FileMode(m)
		hasExplicit = true
	}
	targetMode := os.FileMode(0o644)
	if hasExplicit {
		targetMode = explicitMode
	} else if exists {
		targetMode = info.Mode().Perm()
	}
	label := displayTargetLabel(target, home)
	if exists && rendered == existing {
		if !hasExplicit || info.Mode().Perm() == explicitMode {
			return Result{Spec: specID, Target: target, Status: "ok"}, nil
		}
		note := fmt.Sprintf("mode %04o -> %04o", info.Mode().Perm(), explicitMode)
		if write {
			if msg := fsx.RepairRegularFile(target, info.Mode().Perm(), explicitMode); msg != "" {
				return Result{}, errs.New(errs.CodeRuntime, msg+": "+target)
			}
		}
		return Result{Spec: specID, Target: target, Status: "changed", Reason: note, Diff: "# " + label + ": " + note + "\n"}, nil
	}
	diffText := UnifiedDiff(existing, rendered, "a/"+label, "b/"+label)
	if write {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { // #nosec G301 -- home/parent shell dirs
			return Result{}, err
		}
		if err := fsx.WriteAtomicFile(target, []byte(rendered), targetMode); err != nil {
			return Result{}, errs.New(errs.CodeRuntime, fmt.Sprintf("failed to write shell config file %s: %v", target, err))
		}
	}
	return Result{Spec: specID, Target: target, Status: "changed", Diff: diffText}, nil
}

func planSymlink(specID, link, expected, displayLink, existsErr, foreignErr string) (Result, bool, error) {
	info, err := os.Lstat(link)
	if err != nil {
		if os.IsNotExist(err) {
			return Result{
				Spec:   specID,
				Target: link,
				Status: "changed",
				Reason: "link -> " + expected,
				Diff:   "+ symlink " + displayLink + " -> " + expected + "\n",
			}, true, nil
		}
		return Result{}, false, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return Result{}, false, errs.New(errs.CodeRuntime, existsErr)
	}
	got, err := os.Readlink(link)
	if err != nil {
		return Result{}, false, err
	}
	if got != expected {
		return Result{}, false, errs.New(errs.CodeRuntime, foreignErr)
	}
	return Result{Spec: specID, Target: link, Status: "ok"}, false, nil
}

type pendingLink struct {
	link           string
	target         string
	privateParents bool
}

func syncSkillLinks(source, home string, write bool) ([]Result, error) {
	skillsRoot := filepath.Join(source, "skills")
	catalog := filepath.Join(home, ".agents", "skills")
	if err := fsx.RejectSymlinkPath(filepath.Dir(catalog), home, "skills catalog"); err != nil {
		return nil, err
	}
	catalogInfo, err := os.Lstat(catalog)
	catalogExists := err == nil
	if catalogExists && (catalogInfo.Mode()&os.ModeSymlink != 0 || !catalogInfo.IsDir()) {
		return nil, errs.New(errs.CodeRuntime, "global skills catalog must be a real directory; resolve its owner before applying")
	}
	entries, err := os.ReadDir(skillsRoot)
	if err != nil {
		return nil, err
	}
	activeNames := make(map[string]struct{})
	var skillNames []string
	for _, e := range entries {
		full := filepath.Join(skillsRoot, e.Name())
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			if sm, err := os.Stat(filepath.Join(full, "SKILL.md")); err == nil && sm.Mode().IsRegular() {
				skillNames = append(skillNames, e.Name())
				activeNames[e.Name()] = struct{}{}
			}
		}
	}
	slices.Sort(skillNames)

	var results []Result
	var pending []pendingLink
	for _, name := range skillNames {
		expected := filepath.Join(skillsRoot, name)
		link := filepath.Join(catalog, name)
		res, create, err := planSymlink(
			"skills/"+name,
			link,
			expected,
			"~/.agents/skills/"+name,
			"skill "+name+" already exists; relocate the conflicting package before applying",
			"skill "+name+" belongs to another source; resolve the name collision before applying",
		)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
		if create {
			pending = append(pending, pendingLink{link: link, target: expected})
		}
	}

	var removals []string
	if catalogExists {
		catEntries, err := os.ReadDir(catalog)
		if err != nil {
			return nil, err
		}
		for _, e := range catEntries {
			name := e.Name()
			if _, active := activeNames[name]; active {
				continue
			}
			full := filepath.Join(catalog, name)
			info, err := os.Lstat(full)
			if err != nil || info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			target, err := os.Readlink(full)
			if err != nil {
				continue
			}
			if target == filepath.Join(skillsRoot, name) {
				if _, err := os.Stat(target); os.IsNotExist(err) {
					results = append(results, Result{
						Spec:   "skills/" + name,
						Target: full,
						Status: "changed",
						Reason: "removed retired link",
						Diff:   "- symlink ~/.agents/skills/" + name + " -> " + target + "\n",
					})
					removals = append(removals, full)
				}
			}
		}
	}

	hostLink := filepath.Join(home, hostSkillLink)
	if err := fsx.RejectSymlinkPath(filepath.Dir(hostLink), home, "host skills directory"); err != nil {
		return nil, err
	}
	hostRes, createHost, err := planSymlink(
		"skills/.gemini",
		hostLink,
		hostSkillTarget,
		"~/"+hostSkillLink,
		"~/"+hostSkillLink+" already exists; move its skills into ~/.agents/skills before applying",
		"~/"+hostSkillLink+" belongs to another source; resolve the collision before applying",
	)
	if err != nil {
		return nil, err
	}
	results = append(results, hostRes)
	if createHost {
		pending = append(pending, pendingLink{link: hostLink, target: hostSkillTarget, privateParents: true})
	}

	if write {
		for _, p := range pending {
			if p.privateParents {
				if err := ensurePrivateParents(filepath.Dir(p.link), home); err != nil {
					return nil, err
				}
			} else if err := os.MkdirAll(filepath.Dir(p.link), 0o755); err != nil { // #nosec G301 -- skills catalog dir
				return nil, err
			}
			if err := os.Symlink(p.target, p.link); err != nil {
				return nil, err
			}
		}
		for _, rem := range removals {
			if err := os.Remove(rem); err != nil {
				return nil, err
			}
		}
	}
	return results, nil
}

func defaultSource(home string) string {
	if raw := strings.TrimSpace(os.Getenv("CHEZMOI_SOURCE_DIR")); raw != "" {
		return config.ExpandPath(raw, home)
	}
	return filepath.Join(home, ".local", "share", "chezmoi")
}

func resolveAbsReal(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if res, err := filepath.EvalSymlinks(abs); err == nil {
		return res, nil
	}
	return abs, nil
}

// SyncConfigs evaluates or applies every config spec, shell block spec, skill symlink, and hook under source.
func SyncConfigs(ctx context.Context, opts ConfigsOptions) ([]Result, error) {
	home := opts.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	resolvedHome, err := resolveAbsReal(home)
	if err != nil {
		return nil, err
	}
	resolvedSource, err := resolveAbsReal(opts.Source)
	if err != nil {
		return nil, err
	}
	activeOS := opts.OSName
	if activeOS == "" {
		activeOS = currentOS()
	}
	configDir := filepath.Join(resolvedSource, "configs")
	info, err := os.Stat(configDir)
	if err != nil || !info.IsDir() {
		return nil, errs.New(errs.CodeRuntime, "config specs directory not found: "+configDir)
	}
	entries, err := os.ReadDir(configDir)
	if err != nil {
		return nil, err
	}
	var specFiles []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			specFiles = append(specFiles, filepath.Join(configDir, e.Name()))
		}
	}
	slices.Sort(specFiles)

	var results []Result
	for _, sp := range specFiles {
		res, err := syncOneSpec(sp, resolvedHome, activeOS, opts.Write)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	shellSpec := filepath.Join(configDir, "shell.yaml")
	if si, err := os.Stat(shellSpec); err == nil && si.Mode().IsRegular() {
		shellEntries, err := loadShellSpecs(shellSpec)
		if err != nil {
			return nil, err
		}
		for _, se := range shellEntries {
			res, err := syncOneShellEntry(shellSpec, se, resolvedHome, activeOS, opts.Write)
			if err != nil {
				return nil, err
			}
			results = append(results, res)
		}
	}
	if si, err := os.Stat(filepath.Join(resolvedSource, "skills")); err == nil && si.IsDir() {
		linkRes, err := syncSkillLinks(resolvedSource, resolvedHome, opts.Write)
		if err != nil {
			return nil, err
		}
		results = append(results, linkRes...)
	}
	realHome, _ := os.UserHomeDir()
	realHomeResolved, _ := resolveAbsReal(realHome)
	defSource, _ := resolveAbsReal(defaultSource(resolvedHome))
	isIsolated := resolvedHome != realHomeResolved
	isDefault := resolvedSource == defSource
	if di, err := os.Stat(filepath.Join(resolvedSource, "dot_agents")); err == nil && di.IsDir() && (isIsolated || isDefault) {
		hookRes, err := SyncWorkstationHooks(ctx, HooksOptions{
			Source: resolvedSource,
			Home:   resolvedHome,
			OSName: activeOS,
			Write:  opts.Write,
			Stderr: opts.Stderr,
			Runner: opts.Runner,
		})
		if err != nil {
			return nil, err
		}
		results = append(results, hookRes...)
	}
	return results, nil
}

// Run executes `dot sync` and prints text, diff, or JSON output.
func Run(ctx context.Context, s *state.State, opts Options) error {
	if opts.Diff && (opts.AsJSON || opts.Quiet) {
		return errs.NewUsage("--diff cannot be combined with --json or --quiet")
	}
	home := s.HomeDir()
	rawSource := opts.Source
	if rawSource == "" {
		rawSource = defaultSource(home)
	}
	source, err := resolveAbsReal(config.ExpandPath(rawSource, home))
	if err != nil {
		if opts.Source != "" {
			return errs.NewUsage(fmt.Sprintf("invalid --source path %s: %v", rawSource, err))
		}
		return errs.New(errs.CodeRuntime, fmt.Sprintf("invalid CHEZMOI_SOURCE_DIR %s: %v", rawSource, err))
	}
	write := !opts.Diff && !opts.Check
	results, err := SyncConfigs(ctx, ConfigsOptions{
		Source: source,
		Home:   home,
		Write:  write,
		Stderr: s.Stderr,
		Runner: s.Runner,
	})
	if err != nil {
		return err
	}
	changed := false
	for _, r := range results {
		if r.Status == "changed" {
			changed = true
			break
		}
	}
	switch {
	case opts.AsJSON:
		shown := results
		if opts.Quiet {
			shown = make([]Result, 0)
			for _, r := range results {
				if r.Status == "changed" {
					shown = append(shown, r)
				}
			}
		}
		if shown == nil {
			shown = []Result{}
		}
		if err := report.WriteJSON(s.Stdout, syncJSONReport{
			Schema:  Schema,
			Source:  source,
			Changed: changed,
			Results: shown,
		}); err != nil {
			return err
		}
	case opts.Diff:
		for _, r := range results {
			if r.Diff != "" {
				if _, err := io.WriteString(s.Stdout, r.Diff); err != nil {
					return err
				}
			}
		}
	default:
		color := report.UseColor(s.Stdout, s.NoColor)
		verb := "updated"
		if opts.Check {
			verb = "would update"
		}
		for _, r := range results {
			if opts.Quiet && r.Status != "changed" {
				continue
			}
			shown := report.DisplayPath(r.Target)
			var line string
			switch r.Status {
			case "changed":
				detail := verb
				if r.Reason != "" {
					detail = verb + " (" + r.Reason + ")"
				}
				line = report.Style("+", "pass", color) + " " + report.Style(shown, "bold", color) + ": " + detail + "\n"
			case "skipped":
				note := "skipped"
				if r.Reason != "" {
					note = "skipped (" + r.Reason + ")"
				}
				line = report.Style("○", "dim", color) + " " + shown + ": " + report.Style(note, "dim", color) + "\n"
			default:
				line = report.Style("✓", "dim", color) + " " + shown + ": " + report.Style("ok", "dim", color) + "\n"
			}
			if _, err := io.WriteString(s.Stdout, line); err != nil {
				return err
			}
		}
	}
	if opts.Check && changed {
		return &errs.SilentExitError{Code: 1}
	}
	return nil
}
