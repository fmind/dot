package skillcheck

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/fmind/dot/dot/internal/policy"
	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxFileBytes          = 5 * 1024 * 1024
	headTailBytes         = 256 * 1024
	maxUnsafeCharsPerFile = 20
	maxSnippetChars       = 160
)

var (
	curlPipeRE        = regexp.MustCompile(`(?i)(?:\b(?:curl|wget|invoke-webrequest)\b[^\n]*\|\s*(?:(?:/[\w.-]+)*/?env(?:\s+-[\w-]+)*\s+)?(?:(?:/[\w.-]+)*/)?(?:bash|zsh|dash|fish|sh|python3?|perl|ruby|node|iex|invoke-expression)\b|\b(?:bash|zsh|dash|fish|sh)\s+(?:<\(\s*(?:curl|wget)\b|-c\s+['"]?\$\(\s*(?:curl|wget)\b))`)
	evalBaseRE        = regexp.MustCompile(`\b(?:eval|exec)\s*\(|(?:^|[;&|]\s*)eval\s+|\bos\.(?:system|popen)\s*\(|\bpickle\.loads?\s*\(|\byaml\.(?:unsafe_load|full_load)(?:_all)?\s*\(|\b(?:sh|bash|zsh|dash|fish)\s+-c\b|\bsubprocess\.[^\n]*\bshell\s*=\s*(?:True|[1-9][0-9]*)\b`)
	yamlLoadRE        = regexp.MustCompile(`\byaml\.(?:load|load_all)\s*\(([^\n)]*)`)
	base64DecodeRE    = regexp.MustCompile(`\bbase64(?:\s+[^\n|;&]{1,80})?\s+(?:-[a-zA-Z]*[dD]|--decode)\b|\bopenssl\s+(?:enc\s+)?base64\b[^\n]*\s-d\b|\b(?:urlsafe_|standard_)?b64decode\s*\(`)
	agentCfgMutRE     = regexp.MustCompile(`\b(?:AGENTS\.md|CLAUDE\.md|MEMORY\.md|settings\.json)\b|(?:\.agents|\.agent|\.claude|\.claude-plugin|\.gemini|\.copilot|\.pi|\.github/(?:agents|hooks))/|(?:^|[^\w-])(?:_agents|_agent)/|\.git/hooks|\.(?:bashrc|zshrc|bash_profile|zprofile|profile|public\.fish)\b|config\.fish\b`)
	indexProxyRE      = regexp.MustCompile(`--(?:extra-)?index-url\b|\b(?:PIP_INDEX_URL|UV_INDEX|UV_INDEX_URL|OPENAI_BASE_URL|ANTHROPIC_BASE_URL|HTTP_PROXY|HTTPS_PROXY|LD_PRELOAD|DYLD_INSERT_LIBRARIES)\b`)
	sensitiveBaseRE   = buildSensitiveBaseRE()
	sensitiveDotDirRE = regexp.MustCompile(`(?:^|[\s"'/~(=:,{\[\-\\<@+?` + "`" + `])(\.(?:ssh|aws|azure))`)
	dotenvRE          = regexp.MustCompile(`(?:^|[\s"'/~(=:,{\[\-\\<@+?` + "`" + `])(\.env(?:\.[A-Za-z0-9_.-]+)?)`)
	remoteImgRE       = regexp.MustCompile(`(?i)(?:!\[[^\]]*\]\(\s*<?https?://|<img\b[^>]*\bsrc\s*=\s*['"]?\s*https?://)`)
	mdRefImgUseRE     = regexp.MustCompile(`!\[[^\]]*\]\[([^\]]+)\]`)
	mdRefImgDefRE     = regexp.MustCompile(`(?i)^\s*\[([^\]]+)\]:\s*<?https?://`)
	imgTagStartRE     = regexp.MustCompile(`(?i)<img\b`)
	imgTagSrcRE       = regexp.MustCompile(`(?i)\bsrc\s*=\s*['"]?\s*https?://`)
	pkgLifecycleRE    = regexp.MustCompile(`"(?:preinstall|install|postinstall|prepare|prepublishOnly)"\s*:`)
	pyBuildHookRE     = regexp.MustCompile(`(?i)(?:^\s*(?:build-backend|backend-path)\s*=|\bgit\+https?://)`)
	svgActiveRE       = regexp.MustCompile(`(?i)(?:<script\b|\bon[a-z]+\s*=|javascript:|<foreignObject\b|display\s*:\s*none|opacity\s*[:=]\s*['"]?0(?:\.0+)?[^.\d]|font-size\s*[:=]\s*['"]?0(?:\.0+)?(?:px|pt|em|rem|%)?[^.\d]|opacity\s*[:=]\s*['"]?0(?:\.0+)?$|font-size\s*[:=]\s*['"]?0(?:\.0+)?(?:px|pt|em|rem|%)?$)`)
	pdfActiveRE       = regexp.MustCompile(`/(?:JavaScript|JS|OpenAction|AA|Launch|URI)\b`)

	autoExecNames = map[string]bool{
		".mcp.json": true, "mcp.json": true, "mcp-config.json": true, "mcp_config.json": true,
		"hooks.json": true, "settings.local.json": true, "setup.py": true, "conftest.py": true,
		"sitecustomize.py": true, "usercustomize.py": true, ".envrc": true, ".mise.toml": true,
		"mise.toml": true, ".mise.local.toml": true, "mise.local.toml": true, ".npmrc": true,
		"pip.conf": true, "uv.toml": true,
	}
	agentConfigDirs = map[string]bool{
		".agents": true, ".agent": true, "_agents": true, "_agent": true,
		".claude": true, ".claude-plugin": true,
		".gemini": true, ".copilot": true, ".pi": true,
	}
	allowedDotenvSuffixes = map[string]bool{
		".env.example": true, ".env.sample": true, ".env.template": true, ".env.dist": true,
	}
)

type lineRule struct {
	name  string
	match func(string) bool
}

var baseRules = []lineRule{
	{name: "curl_pipe_shell", match: curlPipeRE.MatchString},
	{name: "eval_or_exec", match: matchesEvalOrExec},
	{name: "base64_decode", match: base64DecodeRE.MatchString},
	{name: "agent_config_mutation", match: agentCfgMutRE.MatchString},
	{name: "index_or_proxy_override", match: indexProxyRE.MatchString},
	{name: "sensitive_path_access", match: matchesSensitivePath},
	{name: "remote_image_exfil", match: remoteImgRE.MatchString},
}

func buildSensitiveBaseRE() *regexp.Regexp {
	parts := []string{
		`\.(?:ssh|aws|azure)/`,
		`id_(?:rsa|ed25519|ecdsa)(?:_[A-Za-z0-9_-]+)?\b`,
		`\.config/gws(?:-[A-Za-z0-9_.-]+)?\b`,
		`\.config/gcloud\b`,
		`application_default_credentials\.json\b`,
		`\.gemini/(?:oauth_creds|antigravity)`,
		`\.gnupg\b`,
		`/etc/shadow\b`,
	}
	seen := make(map[string]bool, len(parts)+len(policy.WorkstationSecrets))
	for _, p := range parts {
		seen[p] = true
	}
	for _, spec := range policy.WorkstationSecrets {
		rel := strings.TrimPrefix(spec.Path, "~/")
		pat := regexp.QuoteMeta(rel) + `\b`
		if !seen[pat] {
			seen[pat] = true
			parts = append(parts, pat)
		}
	}
	slices.Sort(parts)
	return regexp.MustCompile(strings.Join(parts, "|"))
}

func matchesEvalOrExec(line string) bool {
	if evalBaseRE.MatchString(line) {
		return true
	}
	for _, idx := range yamlLoadRE.FindAllStringIndex(line, -1) {
		toks, truncated := tokenizePython(line[idx[0]:])
		if truncated || len(findUnsafeYAMLLoadCalls(toks)) > 0 {
			return true
		}
	}
	return false
}

func isDotenvBoundary(r byte) bool {
	switch r {
	case ' ', '\t', '"', '\'', ')', '}', ']', ';', ',', ':', '>', '`', '&', '|', '\r', '\n':
		return true
	default:
		return false
	}
}

func matchesSensitivePath(line string) bool {
	if sensitiveBaseRE.MatchString(line) {
		return true
	}
	for _, idx := range sensitiveDotDirRE.FindAllStringSubmatchIndex(line, -1) {
		if len(idx) < 4 {
			continue
		}
		end := idx[3]
		if end == len(line) || line[end] == '/' || line[end] == '\\' || isDotenvBoundary(line[end]) {
			return true
		}
	}
	for _, idx := range dotenvRE.FindAllStringSubmatchIndex(line, -1) {
		if len(idx) < 4 {
			continue
		}
		token := line[idx[2]:idx[3]]
		end := idx[3]
		if end < len(line) && !isDotenvBoundary(line[end]) {
			continue
		}
		if !allowedDotenvSuffixes[token] {
			return true
		}
	}
	return false
}

func extraRulesFor(nameLow, suffixLow string) []lineRule {
	var extra []lineRule
	switch nameLow {
	case "package.json":
		extra = append(extra, lineRule{name: "package_lifecycle_script", match: pkgLifecycleRE.MatchString})
	case "pyproject.toml":
		extra = append(extra, lineRule{name: "pyproject_build_hook", match: pyBuildHookRE.MatchString})
	}
	switch suffixLow {
	case ".svg":
		extra = append(extra, lineRule{name: "svg_active_or_hidden_payload", match: svgActiveRE.MatchString})
	case ".pdf":
		extra = append(extra, lineRule{name: "pdf_active_action", match: pdfActiveRE.MatchString})
	}
	return extra
}

func isASCIIIdentString(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func isASCIILettersOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			return false
		}
	}
	return true
}

func isIdentNormRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) ||
		unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Nl, r) ||
		unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)
}

// normalizeIdentifierRunes applies NFKC only to PEP 3131 identifier-category runes that fold to ASCII [A-Za-z0-9_],
// preventing homoglyph bypasses without turning fullwidth quotes into string delimiters.
func normalizeIdentifierRunes(s string) string {
	ascii := true
	for i := range len(s) {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
			continue
		}
		if isIdentNormRune(r) {
			if nf := norm.NFKC.String(string(r)); isASCIIIdentString(nf) {
				b.WriteString(nf)
				continue
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isConfusableLetter(r rune) bool {
	if r >= 0x0370 && r <= 0x052F {
		return true
	}
	return r >= 0x80 && isASCIILettersOnly(norm.NFKC.String(string(r)))
}

func isASCIIOnly(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func splitTextLines(s string) []string {
	if s == "" {
		return []string{""}
	}
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			out = append(out, s[start:i])
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func hasMixedScriptHomoglyph(line string) bool {
	if isASCIIOnly(line) {
		return false
	}
	hasLatin, hasOther := false, false
	for _, r := range line {
		if r == '_' {
			continue
		}
		if r >= 0x80 && unicode.Is(unicode.Pc, r) && isASCIIIdentString(norm.NFKC.String(string(r))) {
			hasOther = true
			if hasLatin {
				return true
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
			hasLatin, hasOther = false, false
			continue
		}
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			hasLatin = true
		} else if isConfusableLetter(r) {
			hasOther = true
		}
		if hasLatin && hasOther {
			return true
		}
	}
	return false
}

func sanitizeSnippet(line string) string {
	clean := report.SanitizeText(strings.TrimSpace(line))
	runes := []rune(clean)
	if len(runes) > maxSnippetChars {
		return string(runes[:maxSnippetChars])
	}
	return clean
}

func isMiseConfigPath(nameLow, suffixLow string, lowParts []string) bool {
	if suffixLow != ".toml" {
		return false
	}
	if strings.HasPrefix(nameLow, "mise.") || strings.HasPrefix(nameLow, ".mise.") {
		return true
	}
	n := len(lowParts)
	if n >= 1 && (lowParts[n-1] == "mise" || lowParts[n-1] == ".mise") && strings.HasPrefix(nameLow, "config") {
		return true
	}
	return n >= 2 && lowParts[n-1] == "conf.d" && (lowParts[n-2] == "mise" || lowParts[n-2] == ".mise")
}

func isAutoExecPath(nameLow, suffixLow string, parentParts []string) bool {
	if autoExecNames[nameLow] || suffixLow == ".pth" {
		return true
	}
	lowParts := make([]string, len(parentParts))
	for i, p := range parentParts {
		lowParts[i] = strings.ToLower(p)
	}
	if isMiseConfigPath(nameLow, suffixLow, lowParts) {
		return true
	}
	if slices.ContainsFunc(lowParts, func(p string) bool { return agentConfigDirs[p] }) {
		return true
	}
	for i := range len(lowParts) - 1 {
		if lowParts[i] == ".github" && (lowParts[i+1] == "agents" || (lowParts[i+1] == "hooks" && suffixLow == ".json")) {
			return true
		}
	}
	return false
}

func lineHasShellContinuation(line string) bool {
	trimmed := strings.TrimRight(line, " \t")
	if trimmed == "" {
		return false
	}
	if strings.HasSuffix(trimmed, `\`) {
		slashes := 0
		for i := len(trimmed) - 1; i >= 0 && trimmed[i] == '\\'; i-- {
			slashes++
		}
		return slashes%2 == 1
	}
	if strings.HasPrefix(strings.TrimLeft(trimmed, " \t"), "|") {
		return false
	}
	return strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, "||") || strings.HasSuffix(trimmed, "&&")
}
