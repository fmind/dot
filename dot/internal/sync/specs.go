package sync

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/fsx"
)

var (
	allowedSpecKeys = []string{"target", "mode", "format", "os", "defaults", "managed", "remove"}
	tokenRe         = regexp.MustCompile(`\$\{([^{}]+)\}`)
	modeRe          = regexp.MustCompile(`^0?[0-7]{3,4}$`)
)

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

func validateSpecObject(specPath string, obj *JSONObject) error {
	var unknown []string
	for _, k := range obj.Keys {
		if !slices.Contains(allowedSpecKeys, k) {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return errs.New(errs.CodeRuntime, specPath+": unknown spec keys: "+strings.Join(unknown, ", "))
	}
	if _, ok := obj.Values["target"].(string); !ok {
		return errs.New(errs.CodeRuntime, specPath+": target must be a string")
	}
	if err := validateSpecEnum(specPath, obj, "format", "unsupported config format", "json", "jsonc"); err != nil {
		return err
	}
	if osVal, ok := obj.Get("os"); ok && osVal != nil {
		if err := validateSpecEnum(specPath, obj, "os", "unsupported os filter", "linux", "darwin"); err != nil {
			return err
		}
	}
	if modeVal, ok := obj.Get("mode"); ok {
		ms, ok := modeVal.(string)
		if !ok || !modeRe.MatchString(ms) {
			return errs.New(errs.CodeRuntime, specPath+": mode must be an octal string like '0600'")
		}
	}
	for _, field := range []string{"defaults", "managed"} {
		if fv, ok := obj.Get(field); ok && fv != nil {
			if _, ok := fv.(*JSONObject); !ok {
				return errs.New(errs.CodeRuntime, specPath+": "+field+" must be an object")
			}
		}
	}
	return validateSpecRemove(specPath, obj)
}

func validateSpecEnum(specPath string, obj *JSONObject, key, errPrefix string, allowed ...string) error {
	val, ok := obj.Get(key)
	if !ok {
		return nil
	}
	s, ok := val.(string)
	if !ok || !slices.Contains(allowed, s) {
		return errs.New(errs.CodeRuntime, fmt.Sprintf("%s: %s %v", specPath, errPrefix, val))
	}
	return nil
}

func validateSpecRemove(specPath string, obj *JSONObject) error {
	rv, ok := obj.Get("remove")
	if !ok || rv == nil {
		return nil
	}
	arr, ok := rv.([]any)
	if !ok {
		return errs.New(errs.CodeRuntime, specPath+": remove must be a list of strings")
	}
	for _, item := range arr {
		if _, ok := item.(string); !ok {
			return errs.New(errs.CodeRuntime, specPath+": remove must be a list of strings")
		}
	}
	return nil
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
	if err := validateSpecObject(specPath, obj); err != nil {
		return nil, err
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
