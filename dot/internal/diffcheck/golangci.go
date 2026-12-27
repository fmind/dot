package diffcheck

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v4"
)

var criticalLinters = []string{
	"bodyclose",
	"contextcheck",
	"depguard",
	"errcheck",
	"errorlint",
	"exhaustive",
	"forbidigo",
	"gochecksumtype",
	"gocognit",
	"gosec",
	"govet",
	"nestif",
	"nilerr",
	"nilnesserr",
	"nilnil",
	"noctx",
	"nolintlint",
	"paralleltest",
	"rowserrcheck",
	"sqlclosecheck",
	"staticcheck",
}

type golangciConfig struct {
	Run struct {
		Tests     *bool    `yaml:"tests"`
		SkipDirs  []string `yaml:"skip-dirs"`
		SkipFiles []string `yaml:"skip-files"`
	} `yaml:"run"`
	Issues struct {
		ExcludeRules []any `yaml:"exclude-rules"`
	} `yaml:"issues"`
	Linters struct {
		Default    string   `yaml:"default"`
		DisableAll bool     `yaml:"disable-all"`
		Enable     []string `yaml:"enable"`
		Disable    []string `yaml:"disable"`
		Exclusions struct {
			Generated   string   `yaml:"generated"`
			WarnUnused  *bool    `yaml:"warn-unused"`
			Paths       []string `yaml:"paths"`
			PathsExcept []string `yaml:"paths-except"`
			Presets     []string `yaml:"presets"`
			Rules       []any    `yaml:"rules"`
		} `yaml:"exclusions"`
		Settings struct {
			Nolintlint struct {
				AllowUnused        *bool `yaml:"allow-unused"`
				RequireExplanation *bool `yaml:"require-explanation"`
				RequireSpecific    *bool `yaml:"require-specific"`
			} `yaml:"nolintlint"`
		} `yaml:"settings"`
	} `yaml:"linters"`
}

func parseGolangciYAML(data []byte) (golangciConfig, error) {
	var cfg golangciConfig
	if len(data) == 0 {
		return cfg, nil
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func boolVal(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func generatedRank(mode string) int {
	switch mode {
	case "disable":
		return 3
	case "strict":
		return 2
	default:
		// Omitted generated defaults to "lax" in golangci-lint v2.
		return 1
	}
}

func generatedLabel(mode string) string {
	if mode == "" {
		return "lax"
	}
	return mode
}

func rulesModified(base, cur []any) bool {
	counts := make(map[string]int, len(base))
	for _, item := range base {
		raw, err := yaml.Marshal(item)
		if err != nil {
			return true
		}
		counts[string(raw)]++
	}
	for _, item := range cur {
		raw, err := yaml.Marshal(item)
		if err != nil {
			return true
		}
		k := string(raw)
		if counts[k] == 0 {
			return true
		}
		counts[k]--
	}
	return false
}

func compareRulesField(label string, base, cur []any, add func(string)) {
	if len(cur) > len(base) {
		add(fmt.Sprintf("added %s (%d -> %d)", label, len(base), len(cur)))
		return
	}
	if rulesModified(base, cur) {
		add("modified " + label)
	}
}

func compareAddedStrings(label string, base, cur []string, add func(string)) {
	for _, item := range cur {
		if !slices.Contains(base, item) {
			add(fmt.Sprintf("added %s: %s", label, item))
		}
	}
}

func checkExclusions(base, cur golangciConfig, add func(string)) {
	compareAddedStrings("linters.exclusions.paths", base.Linters.Exclusions.Paths, cur.Linters.Exclusions.Paths, add)
	for _, item := range base.Linters.Exclusions.PathsExcept {
		if !slices.Contains(cur.Linters.Exclusions.PathsExcept, item) {
			add("removed linters.exclusions.paths-except: " + item)
		}
	}
	compareAddedStrings("linters.exclusions.presets", base.Linters.Exclusions.Presets, cur.Linters.Exclusions.Presets, add)
	if base.Linters.Exclusions.Generated != "" && generatedRank(cur.Linters.Exclusions.Generated) < generatedRank(base.Linters.Exclusions.Generated) {
		add(fmt.Sprintf("linters.exclusions.generated weakened (%s -> %s)", generatedLabel(base.Linters.Exclusions.Generated), generatedLabel(cur.Linters.Exclusions.Generated)))
	}
	if !boolVal(cur.Linters.Exclusions.WarnUnused, false) && boolVal(base.Linters.Exclusions.WarnUnused, false) {
		add("linters.exclusions.warn-unused set to false")
	}
	compareRulesField("linters.exclusions.rules", base.Linters.Exclusions.Rules, cur.Linters.Exclusions.Rules, add)
	compareRulesField("issues.exclude-rules", base.Issues.ExcludeRules, cur.Issues.ExcludeRules, add)
}

func checkNolintlint(base, cur golangciConfig, add func(string)) {
	bn := base.Linters.Settings.Nolintlint
	cn := cur.Linters.Settings.Nolintlint
	if boolVal(cn.AllowUnused, false) && !boolVal(bn.AllowUnused, false) {
		add("nolintlint.allow-unused set to true")
	}
	if !boolVal(cn.RequireExplanation, false) && boolVal(bn.RequireExplanation, false) {
		add("nolintlint.require-explanation set to false")
	}
	if !boolVal(cn.RequireSpecific, false) && boolVal(bn.RequireSpecific, false) {
		add("nolintlint.require-specific set to false")
	}
}

// CompareGolangciYAML structurally compares base and working-tree golangci-lint configs for gate weakening.
func CompareGolangciYAML(path string, baseBytes, curBytes []byte) []Finding {
	cur, err := parseGolangciYAML(curBytes)
	if err != nil {
		return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid YAML: " + err.Error()}}
	}
	base, err := parseGolangciYAML(baseBytes)
	if err != nil {
		base = golangciConfig{}
	}
	var out []Finding
	add := func(detail string) {
		out = append(out, Finding{Path: path, Kind: "gate_weakening", Detail: detail})
	}
	if !boolVal(cur.Run.Tests, true) && boolVal(base.Run.Tests, true) {
		add("run.tests set to false")
	}
	if (cur.Linters.Default == "none" || cur.Linters.Default == "fast" || (cur.Linters.Default == "standard" && base.Linters.Default == "all")) && cur.Linters.Default != base.Linters.Default {
		add("linters.default set to " + cur.Linters.Default)
	}
	if cur.Linters.DisableAll && !base.Linters.DisableAll {
		add("linters.disable-all enabled")
	}
	for _, name := range criticalLinters {
		if slices.Contains(base.Linters.Enable, name) && !slices.Contains(cur.Linters.Enable, name) {
			add("removed critical linter from linters.enable: " + name)
		}
		if slices.Contains(cur.Linters.Disable, name) && !slices.Contains(base.Linters.Disable, name) {
			add("added critical linter to linters.disable: " + name)
		}
	}
	checkExclusions(base, cur, add)
	compareAddedStrings("run.skip-dirs", base.Run.SkipDirs, cur.Run.SkipDirs, add)
	compareAddedStrings("run.skip-files", base.Run.SkipFiles, cur.Run.SkipFiles, add)
	checkNolintlint(base, cur, add)
	return out
}
