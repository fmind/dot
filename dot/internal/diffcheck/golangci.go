package diffcheck

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v4"

	"github.com/fmind/dot/dot/internal/yamlx"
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
		Tests          *bool    `yaml:"tests"`
		IssuesExitCode *int     `yaml:"issues-exit-code"`
		SkipDirs       []string `yaml:"skip-dirs"`
		SkipFiles      []string `yaml:"skip-files"`
	} `yaml:"run"`
	Issues struct {
		ExcludeRules       []yaml.Node `yaml:"exclude-rules"`
		MaxIssuesPerLinter *int        `yaml:"max-issues-per-linter"`
		MaxSameIssues      *int        `yaml:"max-same-issues"`
		New                *bool       `yaml:"new"`
		NewFromRev         string      `yaml:"new-from-rev"`
	} `yaml:"issues"`
	Linters struct {
		Default    string   `yaml:"default"`
		DisableAll bool     `yaml:"disable-all"`
		Enable     []string `yaml:"enable"`
		Disable    []string `yaml:"disable"`
		Exclusions struct {
			Generated   string      `yaml:"generated"`
			WarnUnused  *bool       `yaml:"warn-unused"`
			Paths       []string    `yaml:"paths"`
			PathsExcept []string    `yaml:"paths-except"`
			Presets     []string    `yaml:"presets"`
			Rules       []yaml.Node `yaml:"rules"`
		} `yaml:"exclusions"`
		Settings struct {
			Nolintlint struct {
				AllowUnused        *bool    `yaml:"allow-unused"`
				AllowNoExplanation []string `yaml:"allow-no-explanation"`
				RequireExplanation *bool    `yaml:"require-explanation"`
				RequireSpecific    *bool    `yaml:"require-specific"`
			} `yaml:"nolintlint"`
			Gosec struct {
				Includes   []string `yaml:"includes"`
				Excludes   []string `yaml:"excludes"`
				Severity   string   `yaml:"severity"`
				Confidence string   `yaml:"confidence"`
				Config     struct {
					Global struct {
						Nosec *bool `yaml:"nosec"`
					} `yaml:"global"`
				} `yaml:"config"`
			} `yaml:"gosec"`
			Depguard struct {
				Rules map[string]struct {
					Files []string `yaml:"files"`
					Allow []string `yaml:"allow"`
					Deny  []struct {
						Pkg string `yaml:"pkg"`
					} `yaml:"deny"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
			Forbidigo struct {
				Forbid []yaml.Node `yaml:"forbid"`
			} `yaml:"forbidigo"`
			Govet struct {
				EnableAll *bool    `yaml:"enable-all"`
				Enable    []string `yaml:"enable"`
				Disable   []string `yaml:"disable"`
			} `yaml:"govet"`
			Staticcheck struct {
				Checks []string `yaml:"checks"`
			} `yaml:"staticcheck"`
		} `yaml:"settings"`
	} `yaml:"linters"`
}

func parseGolangciYAML(data []byte) (golangciConfig, error) {
	var cfg golangciConfig
	if len(data) == 0 {
		return cfg, nil
	}
	node, ok, err := yamlx.DecodeSingleDocument(data, ".golangci.yml")
	if err != nil {
		return cfg, err
	}
	if !ok {
		return cfg, nil
	}
	if err := node.Decode(&cfg); err != nil {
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

func canonicalYAMLNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	out := &yaml.Node{
		Kind:  n.Kind,
		Tag:   n.Tag,
		Value: n.Value,
	}
	switch n.Kind {
	case yaml.MappingNode:
		type pair struct {
			key *yaml.Node
			val *yaml.Node
		}
		pairs := make([]pair, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			pairs = append(pairs, pair{
				key: canonicalYAMLNode(n.Content[i]),
				val: canonicalYAMLNode(n.Content[i+1]),
			})
		}
		slices.SortFunc(pairs, func(a, b pair) int {
			return cmp.Or(cmp.Compare(a.key.Value, b.key.Value), cmp.Compare(a.key.Tag, b.key.Tag))
		})
		out.Content = make([]*yaml.Node, 0, len(pairs)*2)
		for _, p := range pairs {
			out.Content = append(out.Content, p.key, p.val)
		}
	case yaml.SequenceNode, yaml.DocumentNode:
		out.Content = make([]*yaml.Node, len(n.Content))
		for i, child := range n.Content {
			out.Content[i] = canonicalYAMLNode(child)
		}
	default:
		// Scalar leaf nodes retain Kind, Tag, and Value without style or comments.
	}
	return out
}

func marshalCanonicalRule(item *yaml.Node) (string, error) {
	raw, err := yaml.Marshal(canonicalYAMLNode(item))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func rulesSubset(sub, super []yaml.Node) bool {
	counts := make(map[string]int, len(super))
	for i := range super {
		k, err := marshalCanonicalRule(&super[i])
		if err != nil {
			return false
		}
		counts[k]++
	}
	for i := range sub {
		k, err := marshalCanonicalRule(&sub[i])
		if err != nil {
			return false
		}
		if counts[k] == 0 {
			return false
		}
		counts[k]--
	}
	return true
}

func compareRulesField(label string, base, cur []yaml.Node, add func(string)) {
	if len(cur) > len(base) {
		add(fmt.Sprintf("added %s (%d -> %d)", label, len(base), len(cur)))
		return
	}
	if !rulesSubset(cur, base) {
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

func defaultLintersRank(mode string) int {
	switch mode {
	case "all":
		return 4
	case "fast":
		return 2
	case "none":
		return 1
	default:
		// Omitted linters.default defaults to "standard" in golangci-lint v2.
		return 3
	}
}

func defaultLintersLabel(mode string) string {
	if mode == "" {
		return "standard"
	}
	return mode
}

func severityRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}

func severityLabel(level string) string {
	if strings.TrimSpace(level) == "" {
		return "low"
	}
	return strings.ToLower(strings.TrimSpace(level))
}

func checkNolintlint(base, cur golangciConfig, add func(string)) {
	bn := base.Linters.Settings.Nolintlint
	cn := cur.Linters.Settings.Nolintlint
	if boolVal(cn.AllowUnused, false) && !boolVal(bn.AllowUnused, false) {
		add("nolintlint.allow-unused set to true")
	}
	compareAddedStrings("linters.settings.nolintlint.allow-no-explanation", bn.AllowNoExplanation, cn.AllowNoExplanation, add)
	if !boolVal(cn.RequireExplanation, false) && boolVal(bn.RequireExplanation, false) {
		add("nolintlint.require-explanation set to false")
	}
	if !boolVal(cn.RequireSpecific, false) && boolVal(bn.RequireSpecific, false) {
		add("nolintlint.require-specific set to false")
	}
}

func checkIssueLimit(label string, base, cur *int, defaultCap int, add func(string)) {
	baseCap := defaultCap
	if base != nil {
		baseCap = *base
	}
	curCap := defaultCap
	if cur != nil {
		curCap = *cur
	}
	if baseCap == 0 && curCap > 0 {
		if cur == nil {
			add(fmt.Sprintf("%s weakened (0 -> default %d)", label, defaultCap))
			return
		}
		add(fmt.Sprintf("%s weakened (0 -> %d)", label, curCap))
		return
	}
	if baseCap > 0 && curCap > 0 && curCap < baseCap {
		add(fmt.Sprintf("%s weakened (%d -> %d)", label, baseCap, curCap))
	}
}

func checkRemovedStrings(label string, base, cur []string, add func(string)) {
	for _, item := range base {
		if !slices.Contains(cur, item) {
			add(fmt.Sprintf("removed %s: %s", label, item))
		}
	}
}

func checkGosecSettings(base, cur golangciConfig, add func(string)) {
	bg, cg := base.Linters.Settings.Gosec, cur.Linters.Settings.Gosec
	if boolVal(bg.Config.Global.Nosec, false) && !boolVal(cg.Config.Global.Nosec, false) {
		add("gosec.config.global.nosec set to false")
	}
	if len(cg.Includes) > 0 && len(bg.Includes) == 0 {
		add("linters.settings.gosec.includes restricts active rules")
	} else {
		checkRemovedStrings("linters.settings.gosec.includes", bg.Includes, cg.Includes, add)
	}
	if severityRank(cg.Severity) > severityRank(bg.Severity) {
		add(fmt.Sprintf("linters.settings.gosec.severity raised (%s -> %s)", severityLabel(bg.Severity), severityLabel(cg.Severity)))
	}
	if severityRank(cg.Confidence) > severityRank(bg.Confidence) {
		add(fmt.Sprintf("linters.settings.gosec.confidence raised (%s -> %s)", severityLabel(bg.Confidence), severityLabel(cg.Confidence)))
	}
	compareAddedStrings("linters.settings.gosec.excludes", bg.Excludes, cg.Excludes, add)
}

func checkDepguardRules(base, cur golangciConfig, add func(string)) {
	brs, crs := base.Linters.Settings.Depguard.Rules, cur.Linters.Settings.Depguard.Rules
	for _, ruleName := range slices.Sorted(maps.Keys(brs)) {
		br := brs[ruleName]
		cr, exists := crs[ruleName]
		if !exists {
			add("removed depguard rule: " + ruleName)
			continue
		}
		basePkgs := make([]string, 0, len(br.Deny))
		for _, d := range br.Deny {
			basePkgs = append(basePkgs, d.Pkg)
		}
		curPkgs := make([]string, 0, len(cr.Deny))
		for _, d := range cr.Deny {
			curPkgs = append(curPkgs, d.Pkg)
		}
		checkRemovedStrings("depguard."+ruleName+".deny", basePkgs, curPkgs, add)
		compareAddedStrings("depguard."+ruleName+".allow", br.Allow, cr.Allow, add)
		if len(cr.Files) > 0 && !slices.Equal(br.Files, cr.Files) {
			add("modified depguard." + ruleName + ".files")
		}
	}
}

func checkLinterSettings(base, cur golangciConfig, add func(string)) {
	checkIssueLimit("issues.max-issues-per-linter", base.Issues.MaxIssuesPerLinter, cur.Issues.MaxIssuesPerLinter, 50, add)
	checkIssueLimit("issues.max-same-issues", base.Issues.MaxSameIssues, cur.Issues.MaxSameIssues, 3, add)
	if boolVal(cur.Issues.New, false) && !boolVal(base.Issues.New, false) {
		add("issues.new enabled")
	}
	if strings.TrimSpace(cur.Issues.NewFromRev) != "" && cur.Issues.NewFromRev != base.Issues.NewFromRev {
		add("issues.new-from-rev set")
	}
	checkGosecSettings(base, cur, add)
	checkDepguardRules(base, cur, add)
	bs, cs := base.Linters.Settings, cur.Linters.Settings
	if len(bs.Forbidigo.Forbid) > 0 && (len(cs.Forbidigo.Forbid) < len(bs.Forbidigo.Forbid) || !rulesSubset(bs.Forbidigo.Forbid, cs.Forbidigo.Forbid)) {
		add("modified linters.settings.forbidigo.forbid")
	}
	if boolVal(bs.Govet.EnableAll, false) && !boolVal(cs.Govet.EnableAll, false) {
		add("govet.enable-all set to false")
	}
	checkRemovedStrings("linters.settings.govet.enable", bs.Govet.Enable, cs.Govet.Enable, add)
	compareAddedStrings("linters.settings.govet.disable", bs.Govet.Disable, cs.Govet.Disable, add)
	for _, chk := range bs.Staticcheck.Checks {
		if !strings.HasPrefix(chk, "-") && !slices.Contains(cs.Staticcheck.Checks, chk) {
			add("removed linters.settings.staticcheck.checks: " + chk)
		}
	}
	for _, chk := range cs.Staticcheck.Checks {
		if strings.HasPrefix(chk, "-") && !slices.Contains(bs.Staticcheck.Checks, chk) {
			add("added linters.settings.staticcheck.checks exclusion: " + chk)
		}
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
		return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid base YAML: " + err.Error()}}
	}
	var out []Finding
	add := func(detail string) {
		out = append(out, Finding{Path: path, Kind: "gate_weakening", Detail: detail})
	}
	if !boolVal(cur.Run.Tests, true) && boolVal(base.Run.Tests, true) {
		add("run.tests set to false")
	}
	if cur.Run.IssuesExitCode != nil && *cur.Run.IssuesExitCode == 0 && (base.Run.IssuesExitCode == nil || *base.Run.IssuesExitCode != 0) {
		add("run.issues-exit-code set to 0")
	}
	if defaultLintersRank(cur.Linters.Default) < defaultLintersRank(base.Linters.Default) {
		add("linters.default set to " + defaultLintersLabel(cur.Linters.Default))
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
	checkLinterSettings(base, cur, add)
	return out
}

type betterleaksConfig struct {
	Prefilter string `toml:"prefilter"`
	Filter    string `toml:"filter"`
	Extend    struct {
		UseDefault *bool `toml:"useDefault"`
	} `toml:"extend"`
}

// CompareBetterleaksTOML structurally compares base and working-tree .betterleaks.toml configs for gate weakening.
func CompareBetterleaksTOML(path string, baseBytes, curBytes []byte) []Finding {
	var cur betterleaksConfig
	if len(curBytes) > 0 {
		if err := toml.Unmarshal(curBytes, &cur); err != nil {
			return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid TOML: " + err.Error()}}
		}
	}
	var base betterleaksConfig
	if len(baseBytes) > 0 {
		if err := toml.Unmarshal(baseBytes, &base); err != nil {
			return []Finding{{Path: path, Kind: "gate_weakening", Detail: "invalid base TOML: " + err.Error()}}
		}
	}
	var out []Finding
	add := func(detail string) {
		out = append(out, Finding{Path: path, Kind: "gate_weakening", Detail: detail})
	}
	if cur.Prefilter != base.Prefilter && strings.TrimSpace(cur.Prefilter) != "" {
		add("modified betterleaks prefilter")
	}
	if cur.Filter != base.Filter && strings.TrimSpace(cur.Filter) != "" {
		add("modified betterleaks filter")
	}
	if len(curBytes) > 0 && !boolVal(cur.Extend.UseDefault, false) {
		if cur.Extend.UseDefault != nil && !*cur.Extend.UseDefault {
			if len(baseBytes) == 0 || boolVal(base.Extend.UseDefault, false) {
				add("betterleaks extend.useDefault set to false")
			}
		} else if len(baseBytes) == 0 || boolVal(base.Extend.UseDefault, false) {
			add("betterleaks extend.useDefault omitted (disables default rules)")
		}
	}
	return out
}
