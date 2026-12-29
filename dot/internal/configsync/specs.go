package configsync

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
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
	tokenRe = regexp.MustCompile(`\$\{([^{}]+)\}`)
	modeRe  = regexp.MustCompile(`^0?[0-7]{3}$`)
)

type configSpec struct {
	Target   string         `json:"target"`
	Mode     string         `json:"mode"`
	Format   string         `json:"format"`
	OS       string         `json:"os"`
	Defaults jsontext.Value `json:"defaults"`
	Managed  jsontext.Value `json:"managed"`
	Remove   []string       `json:"remove"`
}

type rawConfigSpec struct {
	Target   jsontext.Value `json:"target"`
	Mode     jsontext.Value `json:"mode"`
	Format   jsontext.Value `json:"format"`
	OS       jsontext.Value `json:"os"`
	Defaults jsontext.Value `json:"defaults"`
	Managed  jsontext.Value `json:"managed"`
	Remove   jsontext.Value `json:"remove"`
}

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

func decodeOptionalString(raw jsontext.Value, errMsg string) (string, bool, error) {
	if len(raw) == 0 || raw.Kind() == 'n' {
		return "", false, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false, errors.New(errMsg)
	}
	return s, true, nil
}

func validateSpecRemove(specPath string, rawRemove jsontext.Value) ([]string, error) {
	if len(rawRemove) == 0 || rawRemove.Kind() == 'n' {
		return nil, nil
	}
	if rawRemove.Kind() != '[' {
		return nil, errors.New(specPath + ": remove must be a list of strings")
	}
	var items []jsontext.Value
	if err := json.Unmarshal(rawRemove, &items); err != nil {
		return nil, errors.New(specPath + ": remove must be a list of strings")
	}
	out := make([]string, len(items))
	for i, item := range items {
		if item.Kind() != '"' {
			return nil, errors.New(specPath + ": remove must be a list of strings")
		}
		if err := json.Unmarshal(item, &out[i]); err != nil {
			return nil, errors.New(specPath + ": remove must be a list of strings")
		}
	}
	return out, nil
}

func validateSpecObjectField(specPath, name string, val jsontext.Value) (jsontext.Value, error) {
	if len(val) == 0 || val.Kind() == 'n' {
		return nil, nil
	}
	if val.Kind() != '{' {
		return nil, errors.New(specPath + ": " + name + " must be an object")
	}
	return val, nil
}

func validateRawSpec(specPath string, raw rawConfigSpec) (configSpec, error) {
	var spec configSpec
	target, hasTarget, err := decodeOptionalString(raw.Target, specPath+": target must be a string")
	if err != nil || !hasTarget {
		return configSpec{}, errors.New(specPath + ": target must be a string")
	}
	spec.Target = target
	spec.Format = "json"
	if format, hasFormat, ferr := decodeOptionalString(raw.Format, specPath+": unsupported config format"); ferr != nil {
		return configSpec{}, ferr
	} else if hasFormat {
		if format != "json" && format != "jsonc" {
			return configSpec{}, fmt.Errorf("%s: unsupported config format %v", specPath, format)
		}
		spec.Format = format
	}
	if osVal, hasOS, oerr := decodeOptionalString(raw.OS, specPath+": unsupported os filter"); oerr != nil {
		return configSpec{}, oerr
	} else if hasOS {
		if osVal != "linux" && osVal != "darwin" {
			return configSpec{}, fmt.Errorf("%s: unsupported os filter %v", specPath, osVal)
		}
		spec.OS = osVal
	}
	if mode, hasMode, merr := decodeOptionalString(raw.Mode, specPath+": mode must be an octal string like '0600'"); merr != nil {
		return configSpec{}, merr
	} else if hasMode {
		if !modeRe.MatchString(mode) {
			return configSpec{}, errors.New(specPath + ": mode must be an octal string like '0600'")
		}
		spec.Mode = mode
	}
	if spec.Defaults, err = validateSpecObjectField(specPath, "defaults", raw.Defaults); err != nil {
		return configSpec{}, err
	}
	if spec.Managed, err = validateSpecObjectField(specPath, "managed", raw.Managed); err != nil {
		return configSpec{}, err
	}
	if spec.Remove, err = validateSpecRemove(specPath, raw.Remove); err != nil {
		return configSpec{}, err
	}
	return spec, nil
}

func loadSpec(specPath string) (configSpec, error) {
	data, err := fsx.ReadRootFile(filepath.Dir(specPath), filepath.Base(specPath))
	if err != nil {
		return configSpec{}, err
	}
	val := jsontext.Value(data)
	if !val.IsValid() || val.Kind() != '{' {
		return configSpec{}, fmt.Errorf("%s: invalid JSON configuration", specPath)
	}
	var raw rawConfigSpec
	if err := json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)); err != nil {
		if strings.Contains(err.Error(), "unknown object member") {
			return configSpec{}, fmt.Errorf("%s: unknown spec keys: %w", specPath, err)
		}
		return configSpec{}, fmt.Errorf("%s: invalid JSON: %w", specPath, err)
	}
	return validateRawSpec(specPath, raw)
}

func expandSpecObject(raw jsontext.Value, home, specPath string) (map[string]any, error) { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	if len(raw) == 0 {
		return map[string]any{}, nil //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
	}
	parsed, err := jsonc.ParseObject(string(raw), specPath, "json")
	if err != nil {
		return nil, err
	}
	exp, err := expandValue(parsed, home, specPath)
	if err != nil {
		return nil, err
	}
	if obj, ok := exp.(map[string]any); ok { //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
		return obj, nil
	}
	return map[string]any{}, nil //allow:dynamic-map deep-merges arbitrary JSON/JSONC/TOML config specs
}

func mergeLoadedSpec(specPath, target string, spec configSpec, existingText, home string) (rendered, status string, err error) {
	current, err := jsonc.ParseObject(existingText, target, spec.Format)
	if err != nil {
		return "", "", err
	}
	defaults, err := expandSpecObject(spec.Defaults, home, specPath)
	if err != nil {
		return "", "", err
	}
	managed, err := expandSpecObject(spec.Managed, home, specPath)
	if err != nil {
		return "", "", err
	}
	desired := jsonc.DeepMerge(jsonc.DeepMerge(defaults, current), managed)
	for _, k := range spec.Remove {
		delete(desired, k)
	}
	if strings.TrimSpace(existingText) != "" && reflect.DeepEqual(current, desired) {
		return "", "ok", nil
	}
	out, err := jsonc.FormatObject(desired)
	if err != nil {
		return "", "", err
	}
	return out, "changed", nil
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

func parseSpecMode(specPath string, spec configSpec) (os.FileMode, error) {
	modeStr := "0600"
	if spec.Mode != "" {
		modeStr = spec.Mode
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
	target, err := resolveHomeRel(spec.Target, home, specPath)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	mode, err := parseSpecMode(specPath, spec)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	if spec.OS != "" && spec.OS != activeOS {
		return Result{Spec: filepath.Base(specPath), Target: target, Status: "skipped", Reason: spec.OS + " only"}, plannedWrite{}, nil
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
