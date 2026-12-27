package configsync

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/jsonc"
	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
)

var (
	allowedSpecKeys = []string{"target", "mode", "format", "os", "defaults", "managed", "remove"}
	tokenRe         = regexp.MustCompile(`\$\{([^{}]+)\}`)
	modeRe          = regexp.MustCompile(`^0?[0-7]{3}$`)
)

func resolveHomeRel(raw, home, specPath string) (string, error) {
	if !strings.HasPrefix(raw, "~/") || len(raw) <= 2 {
		return "", fmt.Errorf("%s: path must start with '~/': %q", specPath, raw)
	}
	rel := raw[2:]
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s: path escapes home directory: %q", specPath, raw)
	}
	for part := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", fmt.Errorf("%s: path escapes home directory: %q", specPath, raw)
		}
	}
	cleaned := filepath.Clean(rel)
	target := filepath.Clean(filepath.Join(home, cleaned))
	if cleaned == "." || target == filepath.Clean(home) {
		return "", fmt.Errorf("%s: path must not target home directory root: %q", specPath, raw)
	}
	return target, nil
}

func expandString(s, home, specPath string) (any, error) {
	if s == "${builtin:antigravity-deny}" {
		rules := policy.ExpandAntigravityDenyRules(home)
		out := make([]any, len(rules))
		for i, r := range rules {
			out[i] = r
		}
		return out, nil
	}
	var expandErr error
	out := tokenRe.ReplaceAllStringFunc(s, func(m string) string {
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
		expandErr = fmt.Errorf("%s: unknown placeholder ${%s}", specPath, expr)
		return m
	})
	return out, expandErr
}

func expandValue(val any, home, specPath string) (any, error) {
	switch x := val.(type) {
	case string:
		return expandString(x, home, specPath)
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
	case map[string]any: //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
		out := make(map[string]any, len(x)) //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
		for k, val := range x {
			v, err := expandValue(val, home, specPath)
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	default:
		return val, nil
	}
}

func validateSpecObject(specPath string, obj map[string]any) error { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	var unknown []string
	for k := range obj {
		if !slices.Contains(allowedSpecKeys, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return errors.New(specPath + ": unknown spec keys: " + strings.Join(unknown, ", "))
	}
	if _, ok := obj["target"].(string); !ok {
		return errors.New(specPath + ": target must be a string")
	}
	if err := validateSpecEnum(specPath, obj, "format", "unsupported config format", "json", "jsonc"); err != nil {
		return err
	}
	if osVal, ok := obj["os"]; ok && osVal != nil {
		if err := validateSpecEnum(specPath, obj, "os", "unsupported os filter", "linux", "darwin"); err != nil {
			return err
		}
	}
	if modeVal, ok := obj["mode"]; ok {
		ms, ok := modeVal.(string)
		if !ok || !modeRe.MatchString(ms) {
			return errors.New(specPath + ": mode must be an octal string like '0600'")
		}
	}
	for _, field := range []string{"defaults", "managed"} {
		if fv, ok := obj[field]; ok && fv != nil {
			if _, ok := fv.(map[string]any); !ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
				return errors.New(specPath + ": " + field + " must be an object")
			}
		}
	}
	return validateSpecRemove(specPath, obj)
}

func validateSpecEnum(specPath string, obj map[string]any, key, errPrefix string, allowed ...string) error { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	val, ok := obj[key]
	if !ok {
		return nil
	}
	s, ok := val.(string)
	if !ok || !slices.Contains(allowed, s) {
		return fmt.Errorf("%s: %s %v", specPath, errPrefix, val)
	}
	return nil
}

func validateSpecRemove(specPath string, obj map[string]any) error { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	rv, ok := obj["remove"]
	if !ok || rv == nil {
		return nil
	}
	arr, ok := rv.([]any)
	if !ok {
		return errors.New(specPath + ": remove must be a list of strings")
	}
	for _, item := range arr {
		if _, ok := item.(string); !ok {
			return errors.New(specPath + ": remove must be a list of strings")
		}
	}
	return nil
}

func loadSpec(specPath string) (map[string]any, error) { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	data, err := fsx.ReadRootFile(filepath.Dir(specPath), filepath.Base(specPath))
	if err != nil {
		return nil, err
	}
	obj, err := jsonc.ParseObject(string(data), specPath, "json")
	if err != nil {
		return nil, err
	}
	if err := validateSpecObject(specPath, obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func mergeLoadedSpec(specPath, target string, spec map[string]any, existingText, home string) (rendered, status string, err error) { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	format := "json"
	if fv, ok := spec["format"].(string); ok {
		format = fv
	}
	current, err := jsonc.ParseObject(existingText, target, format)
	if err != nil {
		return "", "", err
	}
	defaults := map[string]any{}                         //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	if dv, ok := spec["defaults"].(map[string]any); ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
		exp, err := expandValue(dv, home, specPath)
		if err != nil {
			return "", "", err
		}
		if obj, ok := exp.(map[string]any); ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
			defaults = obj
		}
	}
	managed := map[string]any{}                         //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	if mv, ok := spec["managed"].(map[string]any); ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
		exp, err := expandValue(mv, home, specPath)
		if err != nil {
			return "", "", err
		}
		if obj, ok := exp.(map[string]any); ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
			managed = obj
		}
	}
	desired := jsonc.DeepMerge(jsonc.DeepMerge(defaults, current), managed)
	if rv, ok := spec["remove"].([]any); ok {
		for _, item := range rv {
			if k, ok := item.(string); ok {
				delete(desired, k)
			}
		}
	}
	if strings.TrimSpace(existingText) != "" && reflect.DeepEqual(current, desired) {
		return "", "ok", nil
	}
	return jsonc.FormatObject(desired), "changed", nil
}

const maxSpecFileBytes = 4 << 20

func readRegularUTF8(p, label string) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return "", fmt.Errorf("failed to read %s %s: %w", label, p, err)
	}
	defer func() { _ = root.Close() }()
	data, err := fsx.ReadRootFileBounded(root, filepath.Base(p), maxSpecFileBytes)
	if err != nil {
		return "", fmt.Errorf("failed to read %s %s: %w", label, p, err)
	}
	if !utf8.Valid(data) {
		return "", errors.New(p + " is not valid UTF-8")
	}
	return string(data), nil
}

func ensurePrivateParents(dir, home string) error {
	if err := fsx.RejectSymlinkPath(dir, home, "config directory"); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err == nil && info.IsDir() {
		return nil
	}
	var missing []string
	cur := dir
	for cur != home && cur != filepath.Dir(cur) {
		if _, err := os.Lstat(cur); err == nil {
			break
		}
		missing = append(missing, cur)
		cur = filepath.Dir(cur)
	}
	for _, part := range slices.Backward(missing) {
		if err := os.Mkdir(part, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		dirFD, st, err := fsx.OpenOwnedDir(part)
		if err != nil {
			return err
		}
		if st.Mode&0o7777 != 0o700 {
			if cerr := unix.Fchmod(dirFD, 0o700); cerr != nil {
				_ = unix.Close(dirFD)
				return cerr
			}
		}
		_ = unix.Close(dirFD)
	}
	return nil
}

func displayTargetLabel(target, home string) string {
	return filepath.ToSlash(report.DisplayPathInHome(target, home))
}

func parseSpecMode(specPath string, spec map[string]any) (os.FileMode, error) { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	modeStr := "0600"
	if ms, ok := spec["mode"].(string); ok {
		modeStr = ms
	}
	modeVal, err := strconv.ParseUint(modeStr, 8, 32)
	if err != nil {
		return 0, errors.New(specPath + ": invalid mode")
	}
	return os.FileMode(modeVal), nil
}

func readExistingConfig(target, home string) (text string, info os.FileInfo, exists bool, err error) {
	if err := fsx.RejectSymlinkPath(filepath.Dir(target), home, "config directory"); err != nil {
		return "", nil, false, err
	}
	info, exists, err = fsx.LstatRegular(target, "config file")
	if err != nil || !exists {
		return "", info, exists, err
	}
	text, err = readRegularUTF8(target, "config file")
	return text, info, true, err
}

type plannedWrite struct {
	specID         string
	target         string
	label          string
	rendered       string
	mode           os.FileMode
	curMode        os.FileMode
	privateParents bool
	writeContent   bool
	repairMode     bool
}

func (p plannedWrite) ensureParentDir(home string) error {
	if p.privateParents {
		return ensurePrivateParents(filepath.Dir(p.target), home)
	}
	return os.MkdirAll(filepath.Dir(p.target), 0o755) //nolint:gosec // G301: home/parent shell dirs
}

func (p plannedWrite) apply(home string) error {
	if !p.writeContent {
		if !p.repairMode {
			return nil
		}
		if msg := fsx.RepairRegularFile(p.target, p.curMode, p.mode); msg != "" {
			return errors.New(msg + ": " + p.target)
		}
		return nil
	}
	if err := p.ensureParentDir(home); err != nil {
		return err
	}
	if err := fsx.WriteAtomicFile(p.target, []byte(p.rendered), p.mode); err != nil {
		kind := "config"
		if !p.privateParents {
			kind = "shell config"
		}
		return fmt.Errorf("failed to write %s file %s: %w", kind, p.target, err)
	}
	return nil
}

func planModeRepair(specID, target, label string, curMode, wantMode os.FileMode) (Result, plannedWrite) {
	if curMode == wantMode {
		return Result{Spec: specID, Target: target, Status: "ok"}, plannedWrite{}
	}
	note := fmt.Sprintf("mode %04o -> %04o", curMode, wantMode)
	return Result{
		Spec:   specID,
		Target: target,
		Status: "changed",
		Reason: note,
		Diff:   "# " + label + ": " + note + "\n",
	}, plannedWrite{
		specID:     specID,
		target:     target,
		label:      label,
		mode:       wantMode,
		curMode:    curMode,
		repairMode: true,
	}
}

func planOneSpec(specPath, home, activeOS string, wantDiff bool) (Result, plannedWrite, error) {
	spec, err := loadSpec(specPath)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	rawTarget, _ := spec["target"].(string)
	target, err := resolveHomeRel(rawTarget, home, specPath)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	mode, err := parseSpecMode(specPath, spec)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	if osVal, ok := spec["os"].(string); ok && osVal != activeOS {
		return Result{Spec: filepath.Base(specPath), Target: target, Status: "skipped", Reason: osVal + " only"}, plannedWrite{}, nil
	}
	existing, info, _, err := readExistingConfig(target, home)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	rendered, status, err := mergeLoadedSpec(specPath, target, spec, existing, home)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	label := displayTargetLabel(target, home)
	if status == "ok" {
		res, pw := planModeRepair(filepath.Base(specPath), target, label, info.Mode().Perm(), mode)
		return res, pw, nil
	}
	diffText := ""
	if wantDiff {
		diffText = UnifiedDiff(existing, rendered, "a/"+label, "b/"+label)
	}
	pw := plannedWrite{
		specID:         filepath.Base(specPath),
		target:         target,
		label:          label,
		rendered:       rendered,
		mode:           mode,
		privateParents: true,
		writeContent:   true,
	}
	return Result{Spec: filepath.Base(specPath), Target: target, Status: "changed", Diff: diffText}, pw, nil
}
