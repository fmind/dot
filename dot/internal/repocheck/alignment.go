package repocheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/fmind/dot/dot/internal/fsx"
	"github.com/fmind/dot/dot/internal/yamlx"
)

var (
	dotCLICmdRe  = regexp.MustCompile(`\bdot\s+(?:--?[a-zA-Z0-9-]+(?:=\S+)?\s+)*(?:check|completion|config|context|doctor|harness|login|privacy|pull|review|secret|status|sync|tool|trust)\b`)
	dotCLIArgvRe = regexp.MustCompile(`["']dot["']\s*,\s*(?:["']--?[a-zA-Z0-9-]+["']\s*,\s*)?["'](?:check|completion|config|context|doctor|harness|login|privacy|pull|review|secret|status|sync|tool|trust)["']`)
	dotCLIPathRe = regexp.MustCompile(`(?:\.local/bin/|cmd/)dot\b`)
	dotRepoModRe = regexp.MustCompile(`\bgithub\.com/fmind/dot\b`)
	mdFenceRe    = regexp.MustCompile(`^[ ]{0,3}(` + "`{3,}" + `|~{3,})(.*)$`)
	mdH2Re       = regexp.MustCompile(`^##[ \t]+(.+?)(?:[ \t]+#+)?[ \t]*$`)

	canonicalAgentsH2Base    = []string{"Principles", "Commands", "Layout"}
	canonicalAgentsH2Gotchas = []string{"Principles", "Commands", "Layout", "Gotchas"}

	skipGoSubmodDirs = map[string]bool{
		"bin":          true,
		"claims":       true,
		"dist":         true,
		"docs":         true,
		"node_modules": true,
		"skills":       true,
		"testdata":     true,
		"vendor":       true,
	}
)

func joinSub(sub, rel string) string {
	if sub == "" || sub == "." {
		return rel
	}
	return sub + "/" + rel
}

func detectGoDirs(rootFS *os.Root) []string {
	var found []string
	if hasFile(rootFS, "go.mod") {
		found = append(found, ".")
	}
	f, err := rootFS.Open(".")
	if err != nil {
		return found
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return found
	}
	var subs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || skipGoSubmodDirs[name] {
			continue
		}
		if hasFile(rootFS, name+"/go.mod") {
			subs = append(subs, name)
		}
	}
	slices.Sort(subs)
	return append(found, subs...)
}

// FindDotCLIDependency returns the first non-comment match referencing the workstation-only dot CLI.
func FindDotCLIDependency(content string, includeRepoModule bool) string {
	for line := range strings.SplitSeq(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, re := range []*regexp.Regexp{dotCLICmdRe, dotCLIArgvRe, dotCLIPathRe} {
			if match := re.FindString(line); match != "" {
				return match
			}
		}
		if includeRepoModule {
			if match := dotRepoModRe.FindString(line); match != "" {
				return match
			}
		}
	}
	return ""
}

func listMiseTaskFiles(rootFS *os.Root) []string {
	var out []string
	_ = fs.WalkDir(rootFS.FS(), ".mise/tasks", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // optional tasks directory
		}
		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		out = append(out, filepath.ToSlash(p))
		return nil
	})
	slices.Sort(out)
	return out
}

func hasMiseSecureTaskFile(rootFS *os.Root) bool {
	for _, rel := range listMiseTaskFiles(rootFS) {
		base := filepath.Base(rel)
		if base == "secure" || strings.HasPrefix(base, "secure.") || strings.HasPrefix(base, "secure:") {
			return true
		}
	}
	return false
}

func checkNoDotDependency(rootFS *os.Root, dir, source string, wfNames []string, res *RepoResult) {
	if source != "" && fsx.EvalReal(dir) == fsx.EvalReal(source) {
		return
	}
	candidates := []string{"AGENTS.md", "mise.toml", "lefthook.yml", "lefthook.yaml"}
	for _, wf := range wfNames {
		candidates = append(candidates, ".github/workflows/"+wf)
	}
	candidates = append(candidates, listMiseTaskFiles(rootFS)...)
	for _, rel := range candidates {
		if !hasFile(rootFS, rel) {
			continue
		}
		raw, err := fsx.ReadRootFileBounded(rootFS, rel, maxRepoCheckFileBytes)
		if err != nil {
			if errors.Is(err, fsx.ErrSymlink) {
				res.Drifts = append(res.Drifts, rel+": symlinked file")
			}
			continue
		}
		if match := FindDotCLIDependency(string(raw), false); match != "" {
			res.Drifts = append(res.Drifts, fmt.Sprintf("%s: must not depend on workstation-only dot CLI (%q)", rel, match))
		}
	}
}

type tyTOMLDoc struct {
	Analysis *struct {
		RespectTypeIgnoreComments *bool `toml:"respect-type-ignore-comments"`
	} `toml:"analysis"`
}

func isValidExcludeNewer(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x) != ""
	case time.Time:
		return !x.IsZero()
	case toml.LocalDate:
		return x != (toml.LocalDate{})
	case toml.LocalDateTime:
		return x != (toml.LocalDateTime{})
	default:
		return false
	}
}

func checkTyTOML(rootFS *os.Root, res *RepoResult) {
	raw, err := fsx.ReadRootFileBounded(rootFS, "ty.toml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "ty.toml: unreadable")
		return
	}
	var doc tyTOMLDoc
	if err := toml.Unmarshal(raw, &doc); err != nil {
		res.Drifts = append(res.Drifts, "ty.toml: invalid TOML")
		return
	}
	if doc.Analysis == nil || doc.Analysis.RespectTypeIgnoreComments == nil || *doc.Analysis.RespectTypeIgnoreComments {
		res.Drifts = append(res.Drifts, "ty.toml: set [analysis] respect-type-ignore-comments = false")
	}
}

func checkPythonToolConfig(rootFS *os.Root, doc pyprojectCheckDoc, res *RepoResult) {
	hasUV := hasFile(rootFS, "uv.lock") || (doc.Tool != nil && doc.Tool.UV != nil)
	if hasUV {
		if doc.Tool == nil || doc.Tool.UV == nil || !isValidExcludeNewer(doc.Tool.UV.ExcludeNewer) {
			res.Drifts = append(res.Drifts, "pyproject.toml: missing [tool.uv] exclude-newer")
		}
		if doc.Tool == nil || doc.Tool.UV == nil || doc.Tool.UV.NoBuild == nil || !*doc.Tool.UV.NoBuild {
			res.Drifts = append(res.Drifts, "pyproject.toml: missing [tool.uv] no-build = true")
		}
	}
	if hasFile(rootFS, "ty.toml") {
		checkTyTOML(rootFS, res)
		return
	}
	if doc.Tool != nil && doc.Tool.Ty != nil {
		if doc.Tool.Ty.Analysis == nil || doc.Tool.Ty.Analysis.RespectTypeIgnoreComments == nil || *doc.Tool.Ty.Analysis.RespectTypeIgnoreComments {
			res.Drifts = append(res.Drifts, "pyproject.toml: set [tool.ty.analysis] respect-type-ignore-comments = false")
		}
	}
}

type trivyCheckDoc struct {
	Scan struct {
		Scanners     []string `yaml:"scanners"`
		FilePatterns []string `yaml:"file-patterns"`
	} `yaml:"scan"`
	Vulnerability struct {
		IgnoreUnfixed bool `yaml:"ignore-unfixed"`
	} `yaml:"vulnerability"`
}

func firstGoToolMod(rootFS *os.Root, goDir string) string {
	toolsDir := joinSub(goDir, "tools")
	f, err := rootFS.Open(toolsDir)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	entries, err := f.ReadDir(-1)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".mod") {
			return joinSub(toolsDir, e.Name())
		}
	}
	return ""
}

func checkTrivyAlignment(rootFS *os.Root, goDirs []string, hasBetterleaks bool, res *RepoResult) {
	if !hasFile(rootFS, "trivy.yaml") {
		return
	}
	raw, err := fsx.ReadRootFileBounded(rootFS, "trivy.yaml", maxRepoCheckFileBytes)
	if err != nil {
		res.Drifts = append(res.Drifts, "trivy.yaml: unreadable")
		return
	}
	node, ok, yerr := yamlx.DecodeSingleDocument(raw, "trivy.yaml")
	if yerr != nil {
		res.Drifts = append(res.Drifts, "trivy.yaml: invalid YAML")
		return
	}
	var doc trivyCheckDoc
	if ok {
		if err := node.Decode(&doc); err != nil {
			res.Drifts = append(res.Drifts, "trivy.yaml: invalid YAML")
			return
		}
	}
	if !doc.Vulnerability.IgnoreUnfixed {
		res.Drifts = append(res.Drifts, "trivy.yaml: set vulnerability.ignore-unfixed = true")
	}
	if hasBetterleaks && slices.Contains(doc.Scan.Scanners, "secret") {
		res.Drifts = append(res.Drifts, "trivy.yaml: remove secret from scan.scanners (owned by .betterleaks.toml)")
	}
	for _, goDir := range goDirs {
		sampleMod := firstGoToolMod(rootFS, goDir)
		if sampleMod == "" {
			continue
		}
		hasToolsPattern := slices.ContainsFunc(doc.Scan.FilePatterns, func(p string) bool {
			kind, expr, ok := strings.Cut(p, ":")
			if !ok || kind != "gomod" {
				return false
			}
			re, rerr := regexp.Compile(expr)
			return rerr == nil && re.MatchString(sampleMod)
		})
		if !hasToolsPattern {
			res.Drifts = append(res.Drifts, `trivy.yaml: add gomod:tools/.*\.mod$ to scan.file-patterns`)
			return
		}
	}
}

type dependabotUpdate struct {
	PackageEcosystem string `yaml:"package-ecosystem"`
}

type dependabotCheckDoc struct {
	Updates []dependabotUpdate `yaml:"updates"`
}

func checkContainerAlignment(rootFS *os.Root, miseTools map[string]miseToolSpec, res *RepoResult) {
	if !hasFile(rootFS, "Dockerfile") {
		return
	}
	if miseTools != nil {
		if _, hasHadolint := miseTools["hadolint"]; !hasHadolint {
			res.Warnings = append(res.Warnings, "Dockerfile present without hadolint in mise.toml [tools]")
		}
	}
	if !hasFile(rootFS, ".github/dependabot.yml") {
		return
	}
	raw, err := fsx.ReadRootFileBounded(rootFS, filepath.Join(".github", "dependabot.yml"), maxRepoCheckFileBytes)
	if err != nil {
		if errors.Is(err, fsx.ErrSymlink) {
			res.Warnings = append(res.Warnings, ".github/dependabot.yml: symlinked file")
		}
		return
	}
	node, ok, yerr := yamlx.DecodeSingleDocument(raw, ".github/dependabot.yml")
	if yerr != nil || !ok {
		return
	}
	var doc dependabotCheckDoc
	if err := node.Decode(&doc); err != nil {
		return
	}
	hasDocker := slices.ContainsFunc(doc.Updates, func(u dependabotUpdate) bool {
		return strings.EqualFold(strings.TrimSpace(u.PackageEcosystem), "docker")
	})
	if !hasDocker {
		res.Warnings = append(res.Warnings, "Dockerfile present without docker ecosystem in .github/dependabot.yml")
	}
}

func checkProseAlignment(rootFS *os.Root, tier, stack string, res *RepoResult) {
	if tier != "standard" || stack == "tofu" || !hasDir(rootFS, "docs") {
		return
	}
	if !hasFile(rootFS, ".vale.ini") && !hasFile(rootFS, "dot_config/vale/dot_vale.ini") {
		res.Warnings = append(res.Warnings, "docs/ present without .vale.ini")
	}
	if !hasFile(rootFS, ".typos.toml") {
		res.Warnings = append(res.Warnings, "docs/ present without .typos.toml")
	}
}

func extractMarkdownH2s(text string) []string {
	var out []string
	var fenceChar byte
	var fenceLen int
	clean := strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	for line := range strings.SplitSeq(clean, "\n") {
		if m := mdFenceRe.FindStringSubmatch(line); m != nil {
			marker, rest := m[1], m[2]
			if fenceLen == 0 {
				if marker[0] != '`' || !strings.ContainsRune(rest, '`') {
					fenceChar, fenceLen = marker[0], len(marker)
				}
				continue
			}
			if marker[0] == fenceChar && len(marker) >= fenceLen && strings.TrimSpace(rest) == "" {
				fenceChar, fenceLen = 0, 0
			}
			continue
		}
		if fenceLen > 0 {
			continue
		}
		if m := mdH2Re.FindStringSubmatch(line); m != nil {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

func checkAgentsLayout(rootFS *os.Root, res *RepoResult) {
	if hasFile(rootFS, "bf.yaml") {
		return
	}
	if !hasFile(rootFS, "AGENTS.md") {
		res.Warnings = append(res.Warnings, "missing AGENTS.md")
		return
	}
	raw, err := fsx.ReadRootFileBounded(rootFS, "AGENTS.md", maxRepoCheckFileBytes)
	if err != nil {
		return
	}
	h2s := extractMarkdownH2s(string(raw))
	if slices.Equal(h2s, canonicalAgentsH2Base) || slices.Equal(h2s, canonicalAgentsH2Gotchas) {
		return
	}
	got := "none"
	if len(h2s) > 0 {
		got = strings.Join(h2s, ", ")
	}
	res.Warnings = append(res.Warnings, "AGENTS.md: expected H2 sections Principles, Commands, Layout (optional Gotchas); got "+got)
}
