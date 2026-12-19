# Docs: https://fishshell.com/docs/current/cmds/function.html
function agyp --description "Pick a saved agy conversation for the current workspace (or --all) and resume it"
    set -l all_flag 0
    set -l query_parts
    for arg in $argv
        switch $arg
            case -h --help
                echo "Usage: agyp [-a|--all] [query...]"
                return 0
            case -a --all
                set all_flag 1
            case '-*'
                echo "Usage: agyp [-a|--all] [query...]" >&2
                return 2
            case '*'
                set -a query_parts $arg
        end
    end
    if not command -q fzf
        echo "agyp: fzf is required" >&2
        return 1
    end
    if not command -q python3
        echo "agyp: python3 is required" >&2
        return 1
    end

    set -l db "$HOME/.gemini/antigravity-cli/conversation_summaries.db"
    if not test -f "$db"
        echo "agyp: conversation database not found: $db" >&2
        return 1
    end

    set -l pwd_phys (pwd -P)
    set -l git_root (command git rev-parse --show-toplevel 2>/dev/null)
    if test $status -ne 0 -o -z "$git_root"
        set git_root "$pwd_phys"
    end

    set -l rows (command python3 -I -c '
import json, os, re, sqlite3, sys
from urllib.parse import quote, unquote, urlparse

ANSI = re.compile(r"\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b" + chr(92) + chr(92) + "))")
UUID = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

def clean(value: object, limit: int = 80) -> str:
    text = str(value or "")
    text = ANSI.sub("", text)
    text = " ".join("".join(c if c.isprintable() else " " for c in text).split())
    return text[:limit]

db_path, show_all, git_root, pwd_phys = sys.argv[1:5]
targets = {os.path.realpath(git_root), os.path.realpath(pwd_phys)}
uri = f"file:{quote(db_path)}?mode=ro"
try:
    conn = sqlite3.connect(uri, uri=True, timeout=2.0)
except sqlite3.Error as exc:
    sys.stderr.write(f"agyp: failed to open database: {exc}\n")
    sys.exit(1)

try:
    cur = conn.execute(
        "SELECT conversation_id, title, preview, step_count, last_modified_time, workspace_uris "
        "FROM conversation_summaries "
        "WHERE parent_conversation_id = \"\" AND step_count > 0 "
        "ORDER BY last_modified_time DESC"
    )
    count = 0
    for cid, title, preview, steps, modified, raw_uris in cur:
        if not isinstance(cid, str) or not UUID.fullmatch(cid):
            continue
        try:
            uris = json.loads(raw_uris) if isinstance(raw_uris, str) and raw_uris else []
        except ValueError:
            uris = []
        paths = []
        for raw_uri in uris if isinstance(uris, list) else []:
            if isinstance(raw_uri, str) and raw_uri.startswith("file://"):
                paths.append(os.path.realpath(unquote(urlparse(raw_uri).path)))
        if show_all != "1" and not any(p in targets for p in paths):
            continue
        ts = clean(modified, 16)
        repo_tag = f"[{os.path.basename(paths[0])}] " if show_all == "1" and paths else ""
        shown = clean(title, 64) or clean(preview, 64) or "(untitled)"
        preview_line = clean(preview, 240) or shown
        label = f"{ts}  {repo_tag}{shown} ({steps} steps)"
        sys.stdout.write(f"{label}\t{cid}\t{preview_line}\n")
        count += 1
        if count >= 200:
            break
finally:
    conn.close()
' "$db" "$all_flag" "$git_root" "$pwd_phys")
    if test $status -ne 0
        return 1
    end
    if test (count $rows) -eq 0
        echo "agyp: no saved conversations for $git_root (try agyp --all)" >&2
        return 1
    end

    set -l fzf_args --delimiter=\t --with-nth=1 --prompt="agy> " --preview='printf "%s\n" {3}' --preview-window="down:3:wrap"
    if test (count $query_parts) -gt 0
        set -a fzf_args --query=(string join ' ' -- $query_parts) --select-1 --exit-0
    end
    set -l picked (printf '%s\n' $rows | fzf $fzf_args)
    test -n "$picked"; or return 0

    set -l fields (string split \t -- "$picked")
    set -l cid $fields[2]
    if not string match -qr '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' -- "$cid"
        echo "agyp: invalid conversation id" >&2
        return 1
    end
    agy --conversation "$cid"
end
