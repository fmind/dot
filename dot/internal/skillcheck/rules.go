package skillcheck

import (
	"regexp"
	"slices"
	"strings"

	"github.com/fmind/dot/dot/internal/report"
)

const (
	maxFileBytes          = 5 * 1024 * 1024
	headTailBytes         = 256 * 1024
	maxUnsafeCharsPerFile = 20
	maxSnippetChars       = 160
)

var (
	lineSplitRE     = regexp.MustCompile(`\r\n|\n|\r`)
	wordTokenRE     = regexp.MustCompile(`[A-Za-z\x{0370}-\x{052F}]+`)
	curlPipeRE      = regexp.MustCompile(`(?i)(?:\b(?:curl|wget|invoke-webrequest)\b[^\n]*\|\s*(?:(?:/[\w.-]+)*/?env(?:\s+-[\w-]+)*\s+)?(?:(?:/[\w.-]+)*/)?(?:bash|zsh|dash|fish|sh|python3?|perl|ruby|node|iex|invoke-expression)\b|\b(?:bash|zsh|dash|fish|sh)\s+(?:<\(\s*(?:curl|wget)\b|-c\s+['"]?\$\(\s*(?:curl|wget)\b))`)
	evalBaseRE      = regexp.MustCompile(`\b(?:eval|exec)\s*\(|(?:^|[;&|]\s*)eval\s+|\bos\.(?:system|popen)\s*\(|\bpickle\.loads?\s*\(|\b(?:sh|bash|zsh|dash|fish)\s+-c\b|\bsubprocess\.[^\n]*\bshell\s*=\s*(?:True|[1-9][0-9]*)\b`)
	yamlLoadRE      = regexp.MustCompile(`\byaml\.load\s*\(([^\n)]*)`)
	yamlSafeLoadRE  = regexp.MustCompile(`\b(?:SafeLoader|CSafeLoader|BaseLoader)\b`)
	base64DecodeRE  = regexp.MustCompile(`\bbase64(?:\s+[^\n|;&]{1,80})?\s+(?:-[a-zA-Z]*[dD]|--decode)\b|\bopenssl\s+(?:enc\s+)?base64\b[^\n]*\s-d\b|\b(?:urlsafe_|standard_)?b64decode\s*\(`)
	agentCfgMutRE   = regexp.MustCompile(`\b(?:AGENTS\.md|CLAUDE\.md|MEMORY\.md|settings\.json)\b|(?:\.agents|\.claude|\.claude-plugin|\.gemini|\.copilot|\.pi)/|\.git/hooks|\.(?:bashrc|zshrc|bash_profile|zprofile|profile|public\.fish)\b|config\.fish\b`)
	indexProxyRE    = regexp.MustCompile(`--(?:extra-)?index-url\b|\b(?:PIP_INDEX_URL|UV_INDEX|UV_INDEX_URL|OPENAI_BASE_URL|ANTHROPIC_BASE_URL|HTTP_PROXY|HTTPS_PROXY|LD_PRELOAD|DYLD_INSERT_LIBRARIES)\b`)
	sensitiveBaseRE = regexp.MustCompile(`\.ssh/|id_(?:rsa|ed25519|ecdsa)\b|\.aws/credentials|\.netrc\b|/etc/shadow\b|\.gnupg\b|\.kube/config\b|\.docker/config\.json\b|\.config/gcloud\b|application_default_credentials\.json\b|\.config/gh/hosts\.yml\b|\.config/dot/secrets\b|\.config/gws\b|\.private\.fish\b|\.sonar/sonarqube-cli/tokens\.json\b|\.gemini/(?:oauth_creds|antigravity)|\.pi/agent/auth\.json\b`)
	dotenvRE        = regexp.MustCompile(`(?:^|[\s"'/(=` + "`" + `])(\.env(?:\.[A-Za-z0-9_.-]+)?)`)
	remoteImgRE     = regexp.MustCompile(`(?i)(?:!\[[^\]]*\]\(\s*https?://|<img\b[^>]*\bsrc\s*=\s*['"]?\s*https?://)`)
	pkgLifecycleRE  = regexp.MustCompile(`"(?:preinstall|install|postinstall|prepare|prepublishOnly)"\s*:`)
	pyBuildHookRE   = regexp.MustCompile(`(?i)(?:^\s*(?:build-backend|backend-path)\s*=|\bgit\+https?://)`)
	svgActiveRE     = regexp.MustCompile(`(?i)(?:<script\b|\bon[a-z]+\s*=|javascript:|<foreignObject\b|display\s*:\s*none|opacity\s*[:=]\s*['"]?0(?:\.0+)?[^.\d]|font-size\s*[:=]\s*['"]?0(?:\.0+)?(?:px|pt|em|rem|%)?[^.\d]|opacity\s*[:=]\s*['"]?0(?:\.0+)?$|font-size\s*[:=]\s*['"]?0(?:\.0+)?(?:px|pt|em|rem|%)?$)`)
	pdfActiveRE     = regexp.MustCompile(`/(?:JavaScript|JS|OpenAction|AA|Launch|URI)\b`)

	autoExecNames = map[string]bool{
		".mcp.json": true, "mcp.json": true, "mcp-config.json": true, "mcp_config.json": true,
		"hooks.json": true, "settings.local.json": true, "setup.py": true, "conftest.py": true,
		"sitecustomize.py": true, "usercustomize.py": true, ".envrc": true, ".mise.toml": true,
		"mise.toml": true, ".mise.local.toml": true, "mise.local.toml": true, ".npmrc": true,
		"pip.conf": true, "uv.toml": true,
	}
	agentConfigDirs = map[string]bool{
		".agents": true, ".claude": true, ".claude-plugin": true,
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

func matchesEvalOrExec(line string) bool {
	if evalBaseRE.MatchString(line) {
		return true
	}
	for _, m := range yamlLoadRE.FindAllStringSubmatch(line, -1) {
		if len(m) > 1 && !yamlSafeLoadRE.MatchString(m[1]) {
			return true
		}
	}
	return false
}

func isDotenvBoundary(r byte) bool {
	switch r {
	case ' ', '\t', '"', '\'', ')', ';', ',', '`', '&', '|', '\r', '\n':
		return true
	default:
		return false
	}
}

func matchesSensitivePath(line string) bool {
	if sensitiveBaseRE.MatchString(line) {
		return true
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

func hasMixedScriptHomoglyph(line string) bool {
	for _, token := range wordTokenRE.FindAllString(line, -1) {
		var hasLatin, hasOther bool
		for _, r := range token {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				hasLatin = true
			} else if r >= 0x0370 && r <= 0x052F {
				hasOther = true
			}
			if hasLatin && hasOther {
				return true
			}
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
	if (nameLow == "settings.json" || nameLow == "hooks.json") && slices.ContainsFunc(lowParts, func(p string) bool { return agentConfigDirs[p] }) {
		return true
	}
	if suffixLow == ".json" {
		for i := range len(lowParts) - 1 {
			if lowParts[i] == ".github" && lowParts[i+1] == "hooks" {
				return true
			}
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
	return strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, "||") || strings.HasSuffix(trimmed, "&&")
}
