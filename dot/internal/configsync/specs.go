package configsync

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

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

func expandString(s, home, specPath string, securityFloor *bool, getenv func(string) string) (jsontext.Value, error) {
	if s == "${builtin:antigravity-deny}" {
		if securityFloor != nil {
			*securityFloor = true
		}
		rules := policy.ExpandAntigravityDenyRules(home, getenv)
		raw, err := json.Marshal(rules)
		if err != nil {
			return nil, err
		}
		return jsontext.Value(raw), nil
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
	if expandErr != nil {
		return nil, expandErr
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(raw), nil
}

func expandArray(val jsontext.Value, home, specPath string, securityFloor *bool, getenv func(string) string) (jsontext.Value, error) {
	var items []jsontext.Value
	if err := json.Unmarshal(val, &items); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := jsontext.NewEncoder(&buf)
	if err := enc.WriteToken(jsontext.BeginArray); err != nil {
		return nil, err
	}
	for _, item := range items {
		v, err := expandValue(item, home, specPath, securityFloor, getenv)
		if err != nil {
			return nil, err
		}
		if err := enc.WriteValue(v); err != nil {
			return nil, err
		}
	}
	if err := enc.WriteToken(jsontext.EndArray); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func expandObjectValue(val jsontext.Value, home, specPath string, securityFloor *bool, getenv func(string) string) (jsontext.Value, error) {
	obj, err := jsonc.ParseObject(string(val), specPath, jsonc.FormatJSON)
	if err != nil {
		return nil, err
	}
	for k, v := range obj {
		exp, err := expandValue(v, home, specPath, securityFloor, getenv)
		if err != nil {
			return nil, err
		}
		obj[k] = exp
	}
	raw, err := json.Marshal(obj, json.Deterministic(true))
	if err != nil {
		return nil, err
	}
	return jsontext.Value(raw), nil
}

func expandValue(val jsontext.Value, home, specPath string, securityFloor *bool, getenv func(string) string) (jsontext.Value, error) {
	switch val.Kind() {
	case '"':
		var s string
		if err := json.Unmarshal(val, &s); err != nil {
			return nil, err
		}
		return expandString(s, home, specPath, securityFloor, getenv)
	case '[':
		return expandArray(val, home, specPath, securityFloor, getenv)
	case '{':
		return expandObjectValue(val, home, specPath, securityFloor, getenv)
	default:
		return slices.Clone(val), nil
	}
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

func validateSpec(specPath string, spec configSpec) (configSpec, error) {
	if spec.Target == "" {
		return configSpec{}, errors.New(specPath + ": target must be a string")
	}
	if spec.Format == "" {
		spec.Format = "json"
	} else if spec.Format != "json" && spec.Format != "jsonc" {
		return configSpec{}, fmt.Errorf("%s: unsupported config format %v", specPath, spec.Format)
	}
	if spec.OS != "" && spec.OS != "linux" && spec.OS != "darwin" {
		return configSpec{}, fmt.Errorf("%s: unsupported os filter %v", specPath, spec.OS)
	}
	if spec.Mode != "" && !modeRe.MatchString(spec.Mode) {
		return configSpec{}, errors.New(specPath + ": mode must be an octal string like '0600'")
	}
	var err error
	if spec.Defaults, err = validateSpecObjectField(specPath, "defaults", spec.Defaults); err != nil {
		return configSpec{}, err
	}
	if spec.Managed, err = validateSpecObjectField(specPath, "managed", spec.Managed); err != nil {
		return configSpec{}, err
	}
	return spec, nil
}

func readSpecFileBounded(specPath string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(specPath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return fsx.ReadRootFileBounded(root, filepath.Base(specPath), maxSpecFileBytes)
}

func loadSpec(specPath string) (configSpec, error) {
	data, err := readSpecFileBounded(specPath)
	if err != nil {
		return configSpec{}, err
	}
	val := jsontext.Value(data)
	if !val.IsValid() || val.Kind() != '{' {
		return configSpec{}, fmt.Errorf("%s: invalid JSON configuration", specPath)
	}
	var spec configSpec
	if err := json.Unmarshal(data, &spec, json.RejectUnknownMembers(true)); err != nil {
		if errors.Is(err, json.ErrUnknownName) {
			return configSpec{}, fmt.Errorf("%s: unknown spec keys: %w", specPath, err)
		}
		return configSpec{}, fmt.Errorf("%s: invalid JSON: %w", specPath, err)
	}
	return validateSpec(specPath, spec)
}

func expandSpecObject(raw jsontext.Value, home, specPath string, securityFloor *bool, getenv func(string) string) (jsonc.Object, error) {
	if len(raw) == 0 {
		return jsonc.Object{}, nil
	}
	parsed, err := jsonc.ParseObject(string(raw), specPath, jsonc.FormatJSON)
	if err != nil {
		return nil, err
	}
	out := make(jsonc.Object, len(parsed))
	for k, v := range parsed {
		exp, err := expandValue(v, home, specPath, securityFloor, getenv)
		if err != nil {
			return nil, err
		}
		out[k] = exp
	}
	return out, nil
}

func mergeLoadedSpec(specPath, target string, spec configSpec, existingText, home string, getenv func(string) string) (rendered, status string, securityFloor bool, err error) {
	current, err := jsonc.ParseObject(existingText, target, jsonc.Format(spec.Format))
	if err != nil {
		return "", "", false, err
	}
	defaults, err := expandSpecObject(spec.Defaults, home, specPath, &securityFloor, getenv)
	if err != nil {
		return "", "", false, err
	}
	managed, err := expandSpecObject(spec.Managed, home, specPath, &securityFloor, getenv)
	if err != nil {
		return "", "", false, err
	}
	withDefaults, err := jsonc.DeepMerge(defaults, current)
	if err != nil {
		return "", "", false, err
	}
	desired, err := jsonc.DeepMerge(withDefaults, managed)
	if err != nil {
		return "", "", false, err
	}
	for _, k := range spec.Remove {
		delete(desired, k)
	}
	if strings.TrimSpace(existingText) != "" && jsonc.Equal(current, desired) {
		return "", "ok", securityFloor, nil
	}
	out, err := jsonc.FormatObject(desired)
	if err != nil {
		return "", "", false, err
	}
	return out, "changed", securityFloor, nil
}

const maxSpecFileBytes = 4 << 20

func readRegularUTF8(p, label string) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(p))
	if err != nil {
		return "", fmt.Errorf("failed to read %s %s: %w", label, p, err)
	}
	defer func() { _ = root.Close() }()
	data, err := fsx.ReadRootUTF8Bounded(root, filepath.Base(p), maxSpecFileBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrInvalidUTF8) {
			return "", errors.New(p + " is not valid UTF-8")
		}
		return "", fmt.Errorf("failed to read %s %s: %w", label, p, err)
	}
	return string(data), nil
}

func ensurePrivateParents(dir, home string) error {
	if err := fsx.RejectSymlinkPath(dir, home, "config directory"); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err == nil {
		if info.IsDir() {
			return nil
		}
		return fmt.Errorf("config directory path is not a directory: %s", dir)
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

func planModeRepair(specID, target, label string, curMode, wantMode os.FileMode, wantDiff bool) (Result, plannedWrite) {
	if curMode == wantMode {
		return Result{Spec: specID, Target: target, Status: "ok"}, plannedWrite{}
	}
	note := fmt.Sprintf("mode %04o -> %04o", curMode, wantMode)
	diffText := ""
	if wantDiff {
		diffText = "# " + label + ": " + note + "\n"
	}
	return Result{
		Spec:   specID,
		Target: target,
		Status: "changed",
		Reason: note,
		Diff:   diffText,
	}, plannedWrite{
		specID:     specID,
		target:     target,
		label:      label,
		mode:       wantMode,
		curMode:    curMode,
		repairMode: true,
	}
}

func planOneSpec(specPath, home, activeOS string, wantDiff bool, getenv func(string) string) (Result, plannedWrite, error) {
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
	existing, info, exists, err := readExistingConfig(target, home)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	rendered, status, securityFloor, err := mergeLoadedSpec(specPath, target, spec, existing, home, getenv)
	if err != nil {
		return Result{}, plannedWrite{}, err
	}
	label := displayTargetLabel(target, home)
	if status == "ok" && exists && info != nil {
		res, pw := planModeRepair(filepath.Base(specPath), target, label, info.Mode().Perm(), mode, wantDiff)
		res.SecurityFloor = securityFloor
		return res, pw, nil
	}
	reason := ""
	if exists && info != nil && info.Mode().Perm() != mode {
		reason = fmt.Sprintf("mode %04o -> %04o", info.Mode().Perm(), mode)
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
	return Result{Spec: filepath.Base(specPath), Target: target, Status: "changed", Reason: reason, Diff: diffText, SecurityFloor: securityFloor}, pw, nil
}
