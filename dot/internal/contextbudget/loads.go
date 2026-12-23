package contextbudget

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/fmind/dot/dot/internal/cli"
	"github.com/fmind/dot/dot/internal/config"
	"github.com/fmind/dot/dot/internal/errs"
	"github.com/fmind/dot/dot/internal/report"
)

// SkillLoadsSchema identifies the versioned JSON payload for `dot context loads --json`.
const SkillLoadsSchema = "skillify.skill-loads/v2"

// LoadOptions configures `dot context loads`.
type LoadOptions struct {
	Days   int
	Skills string
	Audit  int
	AsJSON bool
}

// SkillLoadRow reports observed session loads and creation metadata for one catalog skill.
type SkillLoadRow struct {
	Skill   string  `json:"skill"`
	Loads   int     `json:"loads"`
	Created *string `json:"created"`
	IsNew   bool    `json:"is_new"`
}

// SkillLoadsReport is the full `dot context loads --json` report.
type SkillLoadsReport struct {
	Schema                string         `json:"schema"`
	Days                  int            `json:"days"`
	Sessions              int            `json:"sessions"`
	AuditSessionsExcluded int            `json:"audit_sessions_excluded"`
	Skills                []SkillLoadRow `json:"skills"`
}

var (
	skillLoadPathRe = regexp.MustCompile(`(?:^|[/\"'])skills/([a-z0-9][a-z0-9-]*)/(?:SKILL\.md|references/|scripts/|assets/|templates/)`)
	createdDateRe   = regexp.MustCompile(`(?m)^\s*created:\s*["']?(\d{4}-\d{2}-\d{2})["']?\s*$`)
)

func isAgyReadTool(name string) bool {
	return name == "read_file" || name == "view_file"
}

func isCopilotReadTool(name string) bool {
	switch name {
	case "view", "read", "read_file", "view_file":
		return true
	default:
		return false
	}
}

func decodeJSONLLine(line []byte) map[string]any {
	var rec map[string]any
	if err := json.Unmarshal(line, &rec); err != nil {
		repaired := strings.ToValidUTF8(string(line), "\uFFFD")
		if err := json.Unmarshal([]byte(repaired), &rec); err != nil {
			return nil
		}
	}
	return rec
}

func extractSkillMatches(dst map[string]struct{}, raw any) {
	if raw == nil {
		return
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return
	}
	for _, m := range skillLoadPathRe.FindAllSubmatch(encoded, -1) {
		if len(m) == 2 {
			dst[string(m[1])] = struct{}{}
		}
	}
}

type lineLoader func(path string) (map[string]struct{}, error)

func scanJSONL(path string, prefilter func(line []byte) bool, handle func(dst map[string]struct{}, rec map[string]any)) (map[string]struct{}, error) {
	//nolint:gosec // G304: path is a local agent transcript discovered under HOME.
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	loads := make(map[string]struct{})
	reader := bufio.NewReaderSize(f, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 && prefilter(line) {
			if rec := decodeJSONLLine(line); rec != nil {
				handle(loads, rec)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
	}
	return loads, nil
}

func agyLoads(path string) (map[string]struct{}, error) {
	return scanJSONL(path, func(line []byte) bool {
		return bytes.Contains(line, []byte("skills/")) &&
			(bytes.Contains(line, []byte("read_file")) || bytes.Contains(line, []byte("view_file")))
	}, func(dst map[string]struct{}, rec map[string]any) {
		calls, ok := rec["tool_calls"].([]any)
		if !ok {
			return
		}
		for _, item := range calls {
			call, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if name, _ := call["name"].(string); isAgyReadTool(name) {
				extractSkillMatches(dst, call["args"])
			}
		}
	})
}

func handleCopilotEvent(dst map[string]struct{}, rec map[string]any) {
	data, ok := rec["data"].(map[string]any)
	if !ok {
		return
	}
	if rec["type"] == "tool.execution_start" {
		if name, _ := data["toolName"].(string); isCopilotReadTool(name) {
			extractSkillMatches(dst, data["arguments"])
		}
		return
	}
	if rec["type"] != "assistant.message" {
		return
	}
	reqs, ok := data["toolRequests"].([]any)
	if !ok {
		return
	}
	for _, item := range reqs {
		req, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, _ := req["name"].(string); !isCopilotReadTool(name) {
			continue
		}
		rawArgs, hasArgs := req["arguments"]
		if !hasArgs {
			rawArgs = req["args"]
		}
		extractSkillMatches(dst, rawArgs)
	}
}

func copilotLoads(path string) (map[string]struct{}, error) {
	return scanJSONL(path, func(line []byte) bool {
		return bytes.Contains(line, []byte("skills/")) &&
			(bytes.Contains(line, []byte("toolRequests")) || bytes.Contains(line, []byte("tool.execution_start")))
	}, handleCopilotEvent)
}

func piLoads(path string) (map[string]struct{}, error) {
	return scanJSONL(path, func(line []byte) bool {
		return bytes.Contains(line, []byte("skills/")) && bytes.Contains(line, []byte("toolCall"))
	}, func(dst map[string]struct{}, rec map[string]any) {
		if rec["type"] != "message" {
			return
		}
		var content []any
		if msg, ok := rec["message"].(map[string]any); ok {
			content, _ = msg["content"].([]any)
		} else {
			content, _ = rec["content"].([]any)
		}
		for _, item := range content {
			tc, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if tc["type"] == "toolCall" && tc["name"] == "read" {
				extractSkillMatches(dst, tc["arguments"])
			}
		}
	})
}

func fileMtime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func agyTranscripts(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		logs := filepath.Join(root, entry.Name(), ".system_generated", "logs")
		for _, name := range []string{"transcript.jsonl", "transcript_full.jsonl"} {
			candidate := filepath.Join(logs, name)
			if _, ok := fileMtime(candidate); ok {
				out = append(out, candidate)
				break
			}
		}
	}
	return out
}

const agyParentsQuery = "SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != ''"

func agyParentsFromSQLite3(ctx context.Context, sqliteBin, dbPath string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	//nolint:gosec // G204: dbPath is the local agy conversation_summaries.db path.
	cmd := exec.CommandContext(ctx, sqliteBin, "-readonly", "-json", dbPath, agyParentsQuery)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return map[string]string{}, nil
	}
	var rows []struct {
		CID string `json:"conversation_id"`
		PID string `json:"parent_conversation_id"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	parents := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.CID != "" && r.PID != "" && r.CID != r.PID {
			parents[r.CID] = r.PID
		}
	}
	return parents, nil
}

func agyParentsFromPython(ctx context.Context, pyBin, dbPath string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	uri := "file:" + url.PathEscape(dbPath) + "?mode=ro"
	script := `import json, sqlite3, sys
with sqlite3.connect(sys.argv[1], uri=True) as conn:
    rows = conn.execute(sys.argv[2]).fetchall()
print(json.dumps([{"conversation_id": r[0], "parent_conversation_id": r[1]} for r in rows if isinstance(r[0], str) and isinstance(r[1], str) and r[0] and r[1] and r[0] != r[1]]))`
	//nolint:gosec // G204: fallback read-only SQLite query when sqlite3 CLI is absent.
	cmd := exec.CommandContext(ctx, pyBin, "-I", "-c", script, uri, agyParentsQuery)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		CID string `json:"conversation_id"`
		PID string `json:"parent_conversation_id"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	parents := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.CID != "" && r.PID != "" && r.CID != r.PID {
			parents[r.CID] = r.PID
		}
	}
	return parents, nil
}

func agyParents(ctx context.Context, dbPath string) map[string]string {
	if _, ok := fileMtime(dbPath); !ok {
		return nil
	}
	if sqliteBin, err := exec.LookPath("sqlite3"); err == nil {
		if parents, err := agyParentsFromSQLite3(ctx, sqliteBin, dbPath); err == nil {
			return parents
		}
	}
	if pyBin, err := exec.LookPath("python3"); err == nil {
		if parents, err := agyParentsFromPython(ctx, pyBin, dbPath); err == nil {
			return parents
		}
	}
	return nil
}

func agyGroups(ctx context.Context, appDir string, since time.Time) [][]string {
	parents := agyParents(ctx, filepath.Join(appDir, "conversation_summaries.db"))
	type timedPath struct {
		mtime time.Time
		path  string
	}
	grouped := make(map[string][]timedPath)
	for _, p := range agyTranscripts(filepath.Join(appDir, "brain")) {
		mtime, ok := fileMtime(p)
		if !ok {
			continue
		}
		cid := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p))))
		seen := map[string]struct{}{cid: {}}
		for {
			parent, exists := parents[cid]
			if !exists {
				break
			}
			if _, cycle := seen[parent]; cycle {
				break
			}
			seen[parent] = struct{}{}
			cid = parent
		}
		grouped[cid] = append(grouped[cid], timedPath{mtime: mtime, path: p})
	}
	var out [][]string
	for _, entries := range grouped {
		keep := false
		group := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.mtime.Before(since) {
				keep = true
			}
			group = append(group, e.path)
		}
		if keep {
			out = append(out, group)
		}
	}
	return out
}

func copilotGroups(root string, since time.Time) [][]string {
	matches, err := filepath.Glob(filepath.Join(root, "*", "events.jsonl"))
	if err != nil {
		return nil
	}
	var out [][]string
	for _, p := range matches {
		if mtime, ok := fileMtime(p); ok && !mtime.Before(since) {
			out = append(out, []string{p})
		}
	}
	return out
}

func piGroups(root string, since time.Time) [][]string {
	if !isDirFollowing(root) {
		return nil
	}
	var out [][]string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil //nolint:nilerr // skip unreadable session entries
		}
		if mtime, ok := fileMtime(p); ok && !mtime.Before(since) {
			out = append(out, []string{p})
		}
		return nil
	})
	return out
}

type loadSource struct {
	loader lineLoader
	groups [][]string
}

func repoCreatedDates(ctx context.Context, gitBin, parentDir string, entries []resolvedSkill) map[string]string {
	topCtx, topCancel := context.WithTimeout(ctx, 5*time.Second)
	defer topCancel()
	//nolint:gosec // G204: gitBin comes from LookPath and parentDir is a resolved skill directory.
	topOut, err := exec.CommandContext(topCtx, gitBin, "-C", parentDir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil
	}
	rawTop := strings.TrimSpace(string(topOut))
	if rawTop == "" {
		return nil
	}
	repoRoot, err := filepath.EvalSymlinks(rawTop)
	if err != nil {
		repoRoot = rawTop
	}
	relToName := make(map[string]string, len(entries))
	args := make([]string, 0, len(entries)+9)
	args = append(args, "-C", repoRoot, "-c", "core.quotepath=false", "log", "--no-renames", "--diff-filter=A", "--name-only", "--format=%cs", "--")
	for _, e := range entries {
		rel, err := filepath.Rel(repoRoot, e.resolved)
		if err != nil {
			continue
		}
		posix := filepath.ToSlash(rel)
		relToName[posix] = e.name
		args = append(args, posix)
	}
	if len(relToName) == 0 {
		return nil
	}
	logCtx, logCancel := context.WithTimeout(ctx, 10*time.Second)
	defer logCancel()
	//nolint:gosec // G204: gitBin comes from LookPath; paths follow `--`.
	logOut, err := exec.CommandContext(logCtx, gitBin, args...).Output()
	if err != nil {
		return nil
	}
	dates := make(map[string]string)
	currentDate := ""
	for line := range strings.SplitSeq(string(logOut), "\n") {
		trimmed := strings.TrimSpace(line)
		if len(trimmed) == 10 && trimmed[4] == '-' && trimmed[7] == '-' {
			currentDate = trimmed
		} else if currentDate != "" {
			if name, ok := relToName[trimmed]; ok {
				dates[name] = currentDate
			}
		}
	}
	return dates
}

type resolvedSkill struct {
	name     string
	resolved string
}

func gitCreatedDates(ctx context.Context, skillsDir string) map[string]string {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(skillsDir, "*", "SKILL.md"))
	if err != nil {
		return nil
	}
	byRepo := make(map[string][]resolvedSkill)
	for _, skillMD := range matches {
		if _, ok := fileMtime(skillMD); !ok {
			continue
		}
		resolved, err := filepath.EvalSymlinks(skillMD)
		if err != nil {
			continue
		}
		parentDir := filepath.Dir(filepath.Dir(resolved))
		byRepo[parentDir] = append(byRepo[parentDir], resolvedSkill{
			name:     filepath.Base(filepath.Dir(skillMD)),
			resolved: resolved,
		})
	}
	dates := make(map[string]string)
	for parentDir, entries := range byRepo {
		maps.Copy(dates, repoCreatedDates(ctx, gitBin, parentDir, entries))
	}
	return dates
}

func frontmatterCreatedDate(path string) (string, bool) {
	//nolint:gosec // G304: path is a SKILL.md discovered under the measured catalog directory.
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 1500)
	n, _ := io.ReadFull(f, buf)
	text := strings.ToValidUTF8(string(buf[:n]), "\uFFFD")
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return "", false
	}
	end := strings.Index(text[3:], "\n---")
	if end == -1 {
		return "", false
	}
	m := createdDateRe.FindStringSubmatch(text[3 : 3+end])
	if len(m) != 2 {
		return "", false
	}
	return m[1], true
}

func skillCreatedDates(ctx context.Context, skillsDir string, days int) (map[string]string, map[string]bool) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	allDates := gitCreatedDates(ctx, skillsDir)
	if allDates == nil {
		allDates = make(map[string]string)
	}
	matches, _ := filepath.Glob(filepath.Join(skillsDir, "*", "SKILL.md"))
	for _, skillMD := range matches {
		if _, ok := fileMtime(skillMD); !ok {
			continue
		}
		if raw, ok := frontmatterCreatedDate(skillMD); ok {
			allDates[filepath.Base(filepath.Dir(skillMD))] = raw
		}
	}
	valid := make(map[string]string, len(allDates))
	recent := make(map[string]bool)
	for name, raw := range allDates {
		created, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			continue
		}
		valid[name] = raw
		if int(today.Sub(created).Hours()/24) <= days {
			recent[name] = true
		}
	}
	return valid, recent
}

func discoverCatalog(skillsDir string) (map[string]struct{}, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]struct{}{}, nil
		}
		return nil, err
	}
	catalog := make(map[string]struct{})
	for _, entry := range entries {
		skillMD := filepath.Join(skillsDir, entry.Name(), "SKILL.md")
		if _, ok := fileMtime(skillMD); ok {
			catalog[entry.Name()] = struct{}{}
		}
	}
	return catalog, nil
}

func tallyLoadGroup(loader lineLoader, group []string, catalog map[string]struct{}) ([]string, bool) {
	found := make(map[string]struct{})
	readable := false
	for _, p := range group {
		loaded, err := loader(p)
		if err != nil {
			continue
		}
		readable = true
		maps.Copy(found, loaded)
	}
	if !readable {
		return nil, false
	}
	var matched []string
	for name := range found {
		if _, ok := catalog[name]; ok {
			matched = append(matched, name)
		}
	}
	return matched, true
}

// BuildLoadsReport counts sessions that loaded each skill across local agy, Copilot CLI, and Pi transcripts.
func BuildLoadsReport(ctx context.Context, home, skillsDir string, days, audit int) (SkillLoadsReport, error) {
	if days < 1 || audit < 2 {
		return SkillLoadsReport{}, errs.NewUsage("--days must be at least 1 and --audit at least 2")
	}
	catalog, err := discoverCatalog(skillsDir)
	if err != nil {
		return SkillLoadsReport{}, errs.New(errs.CodeRuntime, fmt.Sprintf("unreadable skills directory %s (%v)", skillsDir, err))
	}
	if len(catalog) == 0 {
		return SkillLoadsReport{}, errs.NewUsage("no skills found under " + skillsDir)
	}
	since := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	sources := []loadSource{
		{loader: agyLoads, groups: agyGroups(ctx, filepath.Join(home, ".gemini", "antigravity-cli"), since)},
		{loader: copilotLoads, groups: copilotGroups(filepath.Join(home, ".copilot", "session-state"), since)},
		{loader: piLoads, groups: piGroups(filepath.Join(home, ".pi", "agent", "sessions"), since)},
	}
	counts := make(map[string]int, len(catalog))
	sessions, audits := 0, 0
	for _, src := range sources {
		for _, group := range src.groups {
			matched, ok := tallyLoadGroup(src.loader, group, catalog)
			if !ok {
				continue
			}
			sessions++
			if len(matched) >= audit {
				audits++
				continue
			}
			for _, name := range matched {
				counts[name]++
			}
		}
	}
	allCreated, recent := skillCreatedDates(ctx, skillsDir, days)
	rows := make([]SkillLoadRow, 0, len(catalog))
	for name := range catalog {
		var created *string
		if raw, ok := allCreated[name]; ok {
			created = &raw
		}
		rows = append(rows, SkillLoadRow{
			Skill:   name,
			Loads:   counts[name],
			Created: created,
			IsNew:   recent[name],
		})
	}
	slices.SortFunc(rows, func(a, b SkillLoadRow) int {
		if a.Loads != b.Loads {
			return cmp.Compare(b.Loads, a.Loads)
		}
		return cmp.Compare(a.Skill, b.Skill)
	})
	return SkillLoadsReport{
		Schema:                SkillLoadsSchema,
		Days:                  days,
		Sessions:              sessions,
		AuditSessionsExcluded: audits,
		Skills:                rows,
	}, nil
}

func writeLoadsText(w io.Writer, rep SkillLoadsReport) error {
	if _, err := fmt.Fprintf(w, "Skill loads over %d days · sessions: %d · audits excluded: %d\n", rep.Days, rep.Sessions, rep.AuditSessionsExcluded); err != nil {
		return err
	}
	width := 0
	var loaded, unloaded []SkillLoadRow
	for _, r := range rep.Skills {
		if r.Loads > 0 {
			loaded = append(loaded, r)
			if len(r.Skill) > width {
				width = len(r.Skill)
			}
		} else {
			unloaded = append(unloaded, r)
		}
	}
	for _, r := range loaded {
		if _, err := fmt.Fprintf(w, "%-*s  %d\n", width, r.Skill, r.Loads); err != nil {
			return err
		}
	}
	labels := make([]string, 0, len(unloaded))
	for _, r := range unloaded {
		if r.IsNew && r.Created != nil {
			labels = append(labels, fmt.Sprintf("%s(new:%s)", r.Skill, *r.Created))
		} else {
			labels = append(labels, r.Skill)
		}
	}
	joined := "-"
	if len(labels) > 0 {
		joined = strings.Join(labels, " ")
	}
	_, err := fmt.Fprintf(w, "No observed load (%d): %s\n", len(unloaded), joined)
	return err
}

// RunLoads executes `dot context loads` and writes human or JSON output.
func RunLoads(ctx context.Context, s *cli.State, opts LoadOptions) error {
	home := s.HomeDir()
	skillsDir := opts.Skills
	if skillsDir == "" {
		skillsDir = filepath.Join(home, ".agents", "skills")
	} else {
		skillsDir = config.ExpandPath(skillsDir, home)
	}
	rep, err := BuildLoadsReport(ctx, home, skillsDir, opts.Days, opts.Audit)
	if err != nil {
		return err
	}
	if opts.AsJSON {
		return report.WriteJSON(s.Stdout, rep)
	}
	return writeLoadsText(s.Stdout, rep)
}
