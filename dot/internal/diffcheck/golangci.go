package diffcheck

import (
	"fmt"
	"slices"

	"go.yaml.in/yaml/v4"
)

var criticalLinters = []string{
	"paralleltest",
	"gosec",
	"errcheck",
	"errorlint",
	"gocognit",
	"nestif",
	"nolintlint",
}

type golangciConfig struct {
	Run struct {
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
			Rules []any `yaml:"rules"`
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
	if (cur.Linters.Default == "none" || cur.Linters.Default == "fast") && cur.Linters.Default != base.Linters.Default {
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
	if len(cur.Linters.Exclusions.Rules) > len(base.Linters.Exclusions.Rules) {
		add(fmt.Sprintf("added linters.exclusions.rules (%d -> %d)", len(base.Linters.Exclusions.Rules), len(cur.Linters.Exclusions.Rules)))
	}
	if len(cur.Issues.ExcludeRules) > len(base.Issues.ExcludeRules) {
		add(fmt.Sprintf("added issues.exclude-rules (%d -> %d)", len(base.Issues.ExcludeRules), len(cur.Issues.ExcludeRules)))
	}
	if len(cur.Run.SkipDirs) > len(base.Run.SkipDirs) {
		add("added run.skip-dirs")
	}
	if len(cur.Run.SkipFiles) > len(base.Run.SkipFiles) {
		add("added run.skip-files")
	}
	bn := base.Linters.Settings.Nolintlint
	cn := cur.Linters.Settings.Nolintlint
	if boolVal(cn.AllowUnused, false) && !boolVal(bn.AllowUnused, false) {
		add("nolintlint.allow-unused set to true")
	}
	if cn.RequireExplanation != nil && !*cn.RequireExplanation && boolVal(bn.RequireExplanation, true) {
		add("nolintlint.require-explanation set to false")
	}
	if cn.RequireSpecific != nil && !*cn.RequireSpecific && boolVal(bn.RequireSpecific, true) {
		add("nolintlint.require-specific set to false")
	}
	return out
}
