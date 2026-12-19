# Docs: https://fishshell.com/docs/current/cmds/function.html
function wr --description "Resurrect suspended agy panes across Zellij sessions without starting watch panes"
    set -l all_flag 0
    set -l sessions
    for arg in $argv
        switch $arg
            case -h --help
                echo "Usage: wr [-a|--all] [session...]"
                return 0
            case -a --all
                set all_flag 1
            case '-*'
                echo "Usage: wr [-a|--all] [session...]" >&2
                return 2
            case '*'
                set -a sessions $arg
        end
    end
    if not command -q zellij
        echo "wr: zellij is required" >&2
        return 1
    end
    if not command -q python3
        echo "wr: python3 is required" >&2
        return 1
    end

    command python3 -I -c '
import json, os, re, shlex, shutil, subprocess, sys, time
from pathlib import Path

UUID_RE = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
CMD_UUID_RE = re.compile(r"(?:--conversation|--resume|-r)\s+(" + UUID_RE.pattern + r")")
AGY_CMD_RE = re.compile(r"(?:^|[\s/\"\x27])agy(?:\s|$)")
SESS_RE = re.compile(r"^[A-Za-z0-9._-]+$")
STRIP_PREFIXES = (
    "ANTIGRAVITY_",
    "ZELLIJ",
    "MISE_SHELL",
    "__MISE_",
    "GIT_TERMINAL_PROMPT",
    "GH_PROMPT_DISABLED",
    "CLOUDSDK_CORE_DISABLE_PROMPTS",
)

def safe_sess(name: str) -> bool:
    return name not in {"", ".", ".."} and bool(SESS_RE.fullmatch(name))

def clean_env() -> dict[str, str]:
    env = {k: v for k, v in os.environ.items() if not k.startswith(STRIP_PREFIXES)}
    env["TERM"] = "xterm-256color"
    return env

def list_sessions(zellij_bin: str) -> dict[str, bool]:
    res = subprocess.run(
        [zellij_bin, "list-sessions", "--no-formatting"],
        capture_output=True,
        text=True,
        check=False,
    )
    sessions: dict[str, bool] = {}
    for line in res.stdout.splitlines():
        parts = line.split()
        if not parts or not safe_sess(parts[0]):
            continue
        sessions[parts[0]] = "(EXITED" in line
    return sessions

def exited_with_agy(cache_dir: Path) -> list[str]:
    found: list[str] = []
    info_root = cache_dir / "zellij/contract_version_1/session_info"
    if not info_root.is_dir():
        return found
    for entry in sorted(info_root.iterdir()):
        meta = entry / "session-metadata.kdl"
        layout = entry / "session-layout.kdl"
        if not meta.is_file() or not layout.is_file():
            continue
        if "agy" not in layout.read_text(encoding="utf-8", errors="replace"):
            continue
        match = re.search(r"^name \"([^\"]+)\"", meta.read_text(encoding="utf-8", errors="replace"), re.M)
        if match and safe_sess(match.group(1)):
            found.append(match.group(1))
    return found

def is_held_agy(pane: dict) -> bool:
    if pane.get("is_plugin") or pane.get("is_held") is not True:
        return False
    cmd = str(pane.get("terminal_command") or "")
    if not cmd or not AGY_CMD_RE.search(cmd):
        return False
    try:
        head = shlex.split(cmd)[0]
    except ValueError:
        head = cmd.split()[0]
    return os.path.basename(head) != "mise"

def pane_cid(pane: dict, sess: str, cache_dir: Path) -> str:
    cmd = str(pane.get("terminal_command") or "")
    match = CMD_UUID_RE.search(cmd)
    if match:
        return match.group(1)
    if not safe_sess(sess):
        return ""
    state = cache_dir / "antigravity-cli/zellij-panes" / sess / str(pane.get("id", ""))
    if state.is_file():
        tokens = state.read_text(encoding="utf-8", errors="replace").strip().split()
        if tokens and UUID_RE.fullmatch(tokens[-1]):
            return tokens[-1]
    return ""

def pane_cwd(pane: dict) -> str:
    candidate = pane.get("pane_cwd")
    if not isinstance(candidate, str) or not candidate:
        cmd_state = pane.get("command_state")
        if isinstance(cmd_state, dict) and isinstance(cmd_state.get("cwd"), dict):
            candidate = cmd_state["cwd"].get("path")
    return candidate if isinstance(candidate, str) and os.path.isdir(candidate) else ""

def list_panes(zellij_bin: str, sess: str) -> list[dict]:
    res = subprocess.run(
        [zellij_bin, "--session", sess, "action", "list-panes", "--all", "--json"],
        capture_output=True,
        text=True,
        check=False,
    )
    if res.returncode != 0 or not res.stdout.strip():
        return []
    try:
        data = json.loads(res.stdout)
    except ValueError:
        return []
    return data if isinstance(data, list) else []

def resurrect_session(zellij_bin: str, fish_bin: str, sess: str, exited: bool, cache_dir: Path) -> int:
    if exited:
        subprocess.run([zellij_bin, "attach", "-b", sess], env=clean_env(), check=True)
        time.sleep(0.2)
    panes = list_panes(zellij_bin, sess)
    targets = [p for p in panes if is_held_agy(p)]
    restored = 0
    for idx, pane in enumerate(targets):
        old_id = pane["id"]
        cid = pane_cid(pane, sess, cache_dir)
        cwd = pane_cwd(pane)
        fish_cmd = f"agy --conversation {cid}; exec fish" if cid else "agy --continue; exec fish"
        before = {p["id"] for p in list_panes(zellij_bin, sess) if not p.get("is_plugin")}
        argv = [
            zellij_bin, "--session", sess, "action", "new-pane",
            "--in-place", "--close-replaced-pane",
            "--pane-id", f"terminal_{old_id}",
        ]
        if cwd:
            argv.extend(["--cwd", cwd])
        argv.extend(["--no-focus", "--", fish_bin, "-c", fish_cmd])
        subprocess.run(argv, check=True)
        after = {p["id"] for p in list_panes(zellij_bin, sess) if not p.get("is_plugin")}
        created = sorted(after - before)
        if cid and len(created) == 1:
            res_argv = [zellij_bin, "--session", sess, "action", "set-resurrect-command", "-p", f"terminal_{created[0]}"]
            if cwd:
                res_argv.extend(["--cwd", cwd])
            res_argv.extend(["--", fish_bin, "-c", fish_cmd])
            subprocess.run(res_argv, check=True)
        restored += 1
        if idx + 1 < len(targets):
            time.sleep(0.1)
    if restored:
        subprocess.run([zellij_bin, "--session", sess, "action", "save-session"], check=True)
    print(f"wr: resurrected {restored} agy pane(s) in {sess}")
    return 0

def main() -> int:
    show_all = sys.argv[1] == "1"
    requested = sys.argv[2:]
    zellij_bin = shutil.which("zellij")
    if not zellij_bin:
        sys.stderr.write("wr: zellij not found\n")
        return 1
    shims_fish = os.path.join(os.path.expanduser("~"), ".local/share/mise/shims/fish")
    fish_bin = shims_fish if os.access(shims_fish, os.X_OK) else (shutil.which("fish") or "fish")
    cache_raw = os.environ.get("XDG_CACHE_HOME") or os.path.join(os.path.expanduser("~"), ".cache")
    cache_dir = Path(cache_raw)
    known = list_sessions(zellij_bin)

    if requested:
        targets = requested
    elif show_all:
        targets = [name for name, is_exited in known.items() if not is_exited]
        for name in exited_with_agy(cache_dir):
            if known.get(name) and name not in targets:
                targets.append(name)
    elif os.environ.get("ZELLIJ_SESSION_NAME"):
        targets = [os.environ["ZELLIJ_SESSION_NAME"]]
    else:
        sys.stderr.write("wr: specify a session name or --all outside Zellij\n")
        return 2

    rc = 0
    for sess in targets:
        if not safe_sess(sess):
            sys.stderr.write(f"wr: invalid session name: {sess}\n")
            rc = 2
            continue
        if sess not in known:
            sys.stderr.write(f"wr: unknown session: {sess}\n")
            rc = 1
            continue
        resurrect_session(zellij_bin, fish_bin, sess, known[sess], cache_dir)
    return rc

sys.exit(main())
' "$all_flag" $sessions
end
