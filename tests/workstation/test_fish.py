"""Exercise interactive aliases without loading private shell configuration."""

import json
import os
import pty
import re
import select
import shlex
import sqlite3
import subprocess
import sys
import time
import tomllib
from pathlib import Path

import pytest

from repo_helpers import ROOT, native_binary

_GUARDED_ENV_VARS = frozenset(
    {
        "ANTIGRAVITY_AGENT",
        "CI",
        "COPILOT_CLI",
        "NVIM",
        "PI_CODING_AGENT",
        "SSH_CLIENT",
        "SSH_CONNECTION",
        "SSH_TTY",
        "TERM",
        "TERM_PROGRAM",
        "TMUX",
        "XDG_CACHE_HOME",
        "XDG_CONFIG_HOME",
        "ZELLIJ",
    }
)


def _fish() -> str:
    return str(native_binary("fish") or "fish")


def _run_fish(
    command: str,
    *,
    cwd: Path = ROOT,
    env: dict[str, str] | None = None,
    interactive: bool = False,
    no_config: bool = True,
    timeout: int = 15,
    check: bool = False,
) -> subprocess.CompletedProcess[str]:
    argv = [_fish()]
    if no_config:
        argv.append("--no-config")
    if interactive:
        argv.append("--interactive")
    argv.extend(["--command", command])
    return subprocess.run(
        argv,
        cwd=cwd,
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        encoding="utf-8",
        timeout=timeout,
        check=check,
    )


def test_fish_aliases_load_without_errors() -> None:
    result = _run_fish(
        "source dot_config/fish/conf.d/aliases.fish; or exit 1; abbr --list",
        interactive=True,
        timeout=10,
    )
    assert result.stderr == "", result.stderr
    assert result.returncode == 0, result.stdout
    assert result.stdout.splitlines()


@pytest.mark.skipif(sys.platform != "darwin", reason="Homebrew paths exist only on macOS")
def test_fish_paths_keep_homebrew_ahead_of_usr_local(tmp_path: Path) -> None:
    homebrew, usr_local = "/opt/homebrew/bin", "/usr/local/bin"
    if not (Path(homebrew).is_dir() and Path(usr_local).is_dir()):
        pytest.skip("both Homebrew and /usr/local bin directories are required")
    # Fish rebuilds PATH from fish_user_paths in its shared config, so isolate only user configuration.
    result = _run_fish(
        "source dot_config/fish/conf.d/paths.fish; string join \\n -- $PATH",
        env={**os.environ, "PATH": f"{usr_local}:/usr/bin:/bin:{homebrew}", "XDG_CONFIG_HOME": str(tmp_path)},
        no_config=False,
        timeout=10,
    )
    assert result.returncode == 0, result.stderr
    paths = result.stdout.splitlines()
    assert paths.index(homebrew) < paths.index(usr_local), paths


def _clean_fish_env(tmp_path: Path, **overrides: str) -> dict[str, str]:
    env = {key: value for key, value in os.environ.items() if key not in _GUARDED_ENV_VARS}
    env.update(HOME=str(tmp_path), TERM="xterm-256color")
    env.update(overrides)
    return env


def _drain_pty_streams(
    proc: subprocess.Popen[bytes], master: int, stderr_fd: int, timeout: float
) -> tuple[bytes, bytes]:
    chunks: list[bytes] = []
    stderr_chunks: list[bytes] = []
    deadline = time.monotonic() + timeout
    open_fds = [master, stderr_fd]
    while open_fds:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            proc.kill()
            raise TimeoutError(f"Fish PTY timed out after {timeout}s")
        readable, _, _ = select.select(open_fds, [], [], min(0.2, remaining))
        for fd in readable:
            try:
                data = os.read(fd, 4096)
            except OSError:
                data = b""
            if not data:
                open_fds.remove(fd)
            else:
                (chunks if fd == master else stderr_chunks).append(data)
    return b"".join(chunks), b"".join(stderr_chunks)


def _run_fish_pty(
    command: str,
    *,
    cwd: Path,
    env: dict[str, str],
    timeout: float = 30.0,
) -> tuple[int, str, str]:
    master, slave = pty.openpty()
    proc: subprocess.Popen[bytes] | None = None
    try:
        proc = subprocess.Popen(
            [_fish(), "--no-config", "--interactive", "--command", command],
            cwd=cwd,
            env=env,
            stdin=slave,
            stdout=slave,
            stderr=subprocess.PIPE,
            close_fds=True,
        )
    finally:
        os.close(slave)
    try:
        assert proc.stderr is not None
        raw_out, raw_err = _drain_pty_streams(proc, master, proc.stderr.fileno(), timeout)
        returncode = proc.wait(timeout=5)
        return returncode, raw_out.decode("utf-8").replace("\r\n", "\n"), raw_err.decode("utf-8")
    finally:
        os.close(master)
        if proc is not None:
            if proc.stderr is not None:
                proc.stderr.close()
            if proc.poll() is None:
                proc.kill()
                proc.wait(timeout=5)


def _install_auto_zellij_stubs(tmp_path: Path) -> tuple[Path, Path]:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir(exist_ok=True)
    # Avoid starting real shell integrations or touching their caches.
    for name in ("mise", "fzf", "atuin", "starship", "zoxide"):
        executable = bin_dir / name
        executable.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        executable.chmod(0o755)
    calls = tmp_path / "calls"
    zellij = bin_dir / "zellij"
    zellij.write_text(
        '#!/bin/sh\nprintf "%s\\n" "$*" >> "$ZELLIJ_TEST_CALLS"\nexit "$ZELLIJ_TEST_STATUS"\n',
        encoding="utf-8",
    )
    zellij.chmod(0o755)
    return bin_dir, calls


@pytest.mark.parametrize("exit_status", [0, 1])
def test_zellij_exit_returns_to_shell_without_reattaching(tmp_path: Path, exit_status: int) -> None:
    bin_dir, calls = _install_auto_zellij_stubs(tmp_path)
    env = _clean_fish_env(
        tmp_path,
        XDG_CACHE_HOME=str(tmp_path / "cache"),
        ZELLIJ_TEST_CALLS=str(calls),
        ZELLIJ_TEST_STATUS=str(exit_status),
        TERM_PROGRAM="ghostty",
    )
    returncode, stdout, stderr = _run_fish_pty(
        (
            f'set -gx PATH "{bin_dir}" $PATH; '
            "source dot_config/fish/conf.d/plugins.fish; "
            "emit fish_prompt; echo shell-survived; emit fish_prompt; echo second-prompt"
        ),
        cwd=ROOT,
        env=env,
    )
    assert returncode == 0, stderr
    assert stderr == "", stderr
    assert stdout.splitlines() == ["shell-survived", "second-prompt"]
    assert calls.read_text(encoding="utf-8").splitlines() == ["attach --create main"]


def test_auto_zellij_skips_agent_ci_ssh_and_nested_pty_shells(tmp_path: Path) -> None:
    bin_dir, calls = _install_auto_zellij_stubs(tmp_path)
    env = _clean_fish_env(
        tmp_path,
        XDG_CACHE_HOME=str(tmp_path / "cache"),
        ZELLIJ_TEST_CALLS=str(calls),
        ZELLIJ_TEST_STATUS="0",
        TERM_PROGRAM="ghostty",
    )
    blocked = (
        ("ANTIGRAVITY_AGENT", "1"),
        ("PI_CODING_AGENT", "true"),
        ("COPILOT_CLI", "1"),
        ("CI", "true"),
        ("TERM_PROGRAM", "agy"),
        ("TERM_PROGRAM", "vscode"),
        ("TERM", "dumb"),
        ("ZELLIJ", "0"),
        ("TMUX", "tmux-session"),
        ("NVIM", "nvim-server"),
        ("SSH_CONNECTION", "1.2.3.4 1 5.6.7.8 22"),
        ("SSH_CLIENT", "1.2.3.4 1 22"),
        ("SSH_TTY", "/dev/pts/0"),
    )
    # Run all 13 blocked-environment checks inside one Fish PTY loop to avoid 13 separate PTY spawns.
    checks = " ".join(f'"{k}={v}"' for k, v in blocked)
    script = (
        f'set -gx PATH "{bin_dir}" $PATH; '
        f"for pair in {checks}; "
        "  set -l kv (string split -m1 = -- $pair); "
        "  set -l prev_set 0; set -l prev_val ''; "
        "  if set -q $kv[1]; set prev_set 1; set prev_val $$kv[1]; end; "
        "  set -gx $kv[1] $kv[2]; "
        "  source dot_config/fish/conf.d/plugins.fish; emit fish_prompt; "
        "  if test $prev_set -eq 1; set -gx $kv[1] $prev_val; else; set -e $kv[1]; end; "
        "end; echo survived"
    )
    returncode, stdout, stderr = _run_fish_pty(script, cwd=ROOT, env=env)
    assert returncode == 0, stderr
    assert stderr == "", stderr
    assert stdout.splitlines() == ["survived"]
    assert not calls.exists()


def test_auto_zellij_skips_non_tty_and_attaches_when_term_program_unset_on_pty(tmp_path: Path) -> None:
    bin_dir, calls = _install_auto_zellij_stubs(tmp_path)
    env = _clean_fish_env(
        tmp_path,
        XDG_CACHE_HOME=str(tmp_path / "cache"),
        ZELLIJ_TEST_CALLS=str(calls),
        ZELLIJ_TEST_STATUS="0",
    )
    non_tty = _run_fish(
        f'set -gx PATH "{bin_dir}" $PATH; source dot_config/fish/conf.d/plugins.fish; emit fish_prompt; echo ok',
        env=env,
        interactive=True,
    )
    assert non_tty.returncode == 0, non_tty.stderr
    assert non_tty.stderr == "", non_tty.stderr
    assert non_tty.stdout.splitlines() == ["ok"]
    assert not calls.exists()

    # Unset TERM_PROGRAM on a real TTY must still attach once.
    assert "TERM_PROGRAM" not in env
    returncode, stdout, stderr = _run_fish_pty(
        f'set -gx PATH "{bin_dir}" $PATH; source dot_config/fish/conf.d/plugins.fish; emit fish_prompt; echo attached',
        cwd=ROOT,
        env=env,
    )
    assert returncode == 0, stderr
    assert stderr == "", stderr
    assert stdout.splitlines() == ["attached"]
    assert calls.read_text(encoding="utf-8").splitlines() == ["attach --create main"]


def test_plugins_runs_live_interactive_init(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    calls = tmp_path / "calls"
    for name in ("mise", "fzf", "atuin", "starship", "zoxide"):
        executable = bin_dir / name
        executable.write_text(
            f'#!/bin/sh\nprintf "%s %s\\n" "{name}" "$*" >> "$PLUGIN_TEST_CALLS"\nprintf "set -g stub_{name} live\\n"\n',
            encoding="utf-8",
        )
        executable.chmod(0o755)
    env = _clean_fish_env(tmp_path, PLUGIN_TEST_CALLS=str(calls), ZELLIJ="0")
    cmd = (
        f'set -gx PATH "{bin_dir}" $PATH; '
        "source dot_config/fish/conf.d/plugins.fish; "
        'printf "mise=%s atuin=%s fzf=%s starship=%s zoxide=%s\\n" '
        '"$stub_mise" "$stub_atuin" "$stub_fzf" "$stub_starship" "$stub_zoxide"'
    )
    result = _run_fish(cmd, env=env, interactive=True)
    assert result.returncode == 0, result.stderr
    assert result.stderr == "", result.stderr
    assert result.stdout.strip() == "mise=live atuin=live fzf=live starship=live zoxide=live"
    assert calls.read_text(encoding="utf-8").splitlines() == [
        "mise activate fish",
        "fzf --fish",
        "atuin init fish --disable-ai",
        "starship init fish --print-full-init",
        "zoxide init fish",
    ]

    # Empty tool output sources cleanly with zero errors.
    empty_env = _clean_fish_env(tmp_path / "empty", PLUGIN_TEST_CALLS=str(tmp_path / "empty-calls"), ZELLIJ="0")
    empty_bin = tmp_path / "empty-bin"
    empty_bin.mkdir()
    for name in ("mise", "fzf", "atuin", "starship", "zoxide"):
        exe = empty_bin / name
        exe.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        exe.chmod(0o755)
    empty_run = _run_fish(
        f'set -gx PATH "{empty_bin}" $PATH; source dot_config/fish/conf.d/plugins.fish',
        env=empty_env,
        interactive=True,
    )
    assert empty_run.returncode == 0, empty_run.stderr
    assert empty_run.stderr == "", empty_run.stderr


@pytest.mark.parametrize("case", ["versioned", "quoted", "shim"])
def test_starship_init_survives_version_upgrade_and_prune(tmp_path: Path, case: str) -> None:
    def write_starship(path: Path, label: str, emitted_bin: Path | None = None) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        raw_path = str(emitted_bin or path)
        if case == "quoted":
            # Match Starship's Rust shell quoting ('\'') alongside POSIX shlex.quote ('"'"').
            left_invoked = "'" + raw_path.replace("'", r"'\''") + "'"
            right_invoked = shlex.quote(raw_path)
        else:
            left_invoked = right_invoked = shlex.quote(raw_path)
        path.write_text(
            "#!/bin/sh\n"
            'if [ "$1" = "init" ]; then\n'
            "  cat <<'EOF'\n"
            "function fish_prompt\n"
            "    if false\n"
            "        printf '> '\n"
            "    else\n"
            f'        {left_invoked} prompt --terminal-width="$COLUMNS"\n'
            "    end\n"
            "end\n"
            "function fish_right_prompt\n"
            "    if false\n"
            '        printf ""\n'
            "    else\n"
            f'        {right_invoked} prompt --right --terminal-width="$COLUMNS"\n'
            "    end\n"
            "end\n"
            "# keep comment mentioning transient prompt untouched\n"
            "function enable_transience --description 'enable transient prompt keybindings'\n"
            "    true\n"
            "end\n"
            "EOF\n"
            "  exit 0\n"
            "fi\n"
            'if [ "$1" = "prompt" ] && [ "$2" = "--right" ]; then\n'
            f'  printf "right-{label}\\n"\n'
            "  exit 0\n"
            "fi\n"
            'if [ "$1" = "prompt" ]; then\n'
            f'  printf "left-{label}\\n"\n'
            "  exit 0\n"
            "fi\n"
            "exit 1\n",
            encoding="utf-8",
        )
        path.chmod(0o755)

    # Stub the other plugin binaries so only starship's generated init script runs.
    stub_dir = tmp_path / "stubs"
    stub_dir.mkdir()
    for name in ("mise", "fzf", "atuin", "zoxide"):
        exe = stub_dir / name
        exe.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
        exe.chmod(0o755)

    v1_dir = tmp_path / ("dir with space'quote" if case == "quoted" else "installs/starship/1.27.0")
    v2_dir = tmp_path / "installs/starship/1.28.0"
    v1_bin = v1_dir / "starship"
    v2_bin = v2_dir / "starship"
    write_starship(v1_bin, "v1")
    write_starship(v2_bin, "v2")

    initial_dir = v1_dir
    if case == "shim":
        # A mise shim resolves to mise itself while the delegated starship emits the versioned install path.
        initial_dir = tmp_path / "shims"
        write_starship(initial_dir / "starship", "v1", emitted_bin=v1_bin)

    home = tmp_path / "home"
    home.mkdir()
    env = _clean_fish_env(home, ZELLIJ="0")
    cmd = (
        f"set -gx PATH {shlex.quote(str(initial_dir))} {shlex.quote(str(stub_dir))} $PATH; "
        "source dot_config/fish/conf.d/plugins.fish; "
        'printf "before=%s|%s\\n" (fish_prompt) (fish_right_prompt); '
        f"rm -rf -- {shlex.quote(str(v1_dir))}; "
        f"set -gx PATH {shlex.quote(str(v2_dir))} {shlex.quote(str(stub_dir))} $PATH; "
        'printf "after=%s|%s\\n" (fish_prompt) (fish_right_prompt); '
        "functions fish_prompt fish_right_prompt enable_transience"
    )
    result = _run_fish(cmd, env=env, interactive=True)
    assert result.returncode == 0, result.stderr
    assert result.stderr == "", result.stderr
    lines = result.stdout.splitlines()
    assert lines[:2] == ["before=left-v1|right-v1", "after=left-v2|right-v2"]
    body = "\n".join(lines[2:])
    assert str(v1_dir) not in body
    assert body.count("command starship prompt ") == 2
    assert "--description 'enable transient prompt keybindings'" in body


def test_config_fish_skips_unsafe_local_fish_files_without_errors(tmp_path: Path) -> None:
    base_cmd = "source dot_config/fish/config.fish"
    env = _clean_fish_env(tmp_path, ZELLIJ="0", TERM_PROGRAM="ghostty")

    # Non-regular, unreadable, or symlinked ~/.public.fish and ~/.private.fish are skipped cleanly.
    for filename, var_name in ((".public.fish", "LOCAL_PUBLIC_OK"), (".private.fish", "LOCAL_PRIVATE_OK")):
        local_fish = tmp_path / filename
        target = tmp_path / f"{filename}.target"
        target.write_text(f"set -gx {var_name} sym\n", encoding="utf-8")
        local_fish.symlink_to(target)
        res_sym = _run_fish(
            f'{base_cmd}; if set -q {var_name}; echo "SYM=1"; else; echo "SYM=0"; end',
            env=env,
            interactive=True,
        )
        assert res_sym.returncode == 0
        assert res_sym.stderr == ""
        assert res_sym.stdout.splitlines() == ["SYM=0"]
        local_fish.unlink()
        target.unlink()

        local_fish.mkdir()
        res_dir = _run_fish(base_cmd, env=env, interactive=True)
        assert res_dir.returncode == 0
        assert res_dir.stderr == ""
        local_fish.rmdir()

        if os.geteuid() != 0:
            local_fish.write_text(f"set -gx {var_name} unreadable\n", encoding="utf-8")
            local_fish.chmod(0o000)
            try:
                res_perm = _run_fish(base_cmd, env=env, interactive=True)
                assert res_perm.returncode == 0
                assert res_perm.stderr == ""
            finally:
                local_fish.chmod(0o600)
                local_fish.unlink()

    # Regular ~/.public.fish and 0600 ~/.private.fish are sourced in order (private overrides public).
    public_fish, private_fish = tmp_path / ".public.fish", tmp_path / ".private.fish"
    public_fish.write_text("set -gx PUBLIC_OK loaded\nset -gx LOAD_ORDER public\n", encoding="utf-8")
    public_fish.chmod(0o644)
    private_fish.write_text("set -gx PRIVATE_OK loaded\nset -gx LOAD_ORDER private\n", encoding="utf-8")
    private_fish.chmod(0o600)
    res_ok = _run_fish(
        f'{base_cmd}; printf "PUB=%s PRIV=%s ORDER=%s\\n" "$PUBLIC_OK" "$PRIVATE_OK" "$LOAD_ORDER"',
        env=env,
        interactive=True,
    )
    assert res_ok.returncode == 0
    assert res_ok.stderr == ""
    assert res_ok.stdout.splitlines() == ["PUB=loaded PRIV=loaded ORDER=private"]


def test_theme_fish_loads_fmind_colors_without_errors(tmp_path: Path) -> None:
    themes_dir = tmp_path / ".config/fish/themes"
    themes_dir.mkdir(parents=True)
    theme_file = themes_dir / "fmind.theme"
    theme_file.write_text(
        "# comment\n"
        "\n"
        "fish_color_command 174ea6\n"
        "fish_color_keyword 174ea6 --bold\n"
        "fish_color_valid_path --underline\n"
        "fish_pager_color_background --background=ffffff\n",
        encoding="utf-8",
    )
    env = _clean_fish_env(tmp_path, XDG_CONFIG_HOME=str(tmp_path / ".config"))
    theme_cmd = (
        "source dot_config/fish/conf.d/theme.fish; "
        "set_color $fish_color_command >/dev/null; or exit 1; "
        "set_color $fish_color_keyword >/dev/null; or exit 1; "
        'printf "cmd=%s\\nkw=%s\\n" '
        "(string join , -- $fish_color_command) "
        "(string join , -- $fish_color_keyword)"
    )
    result = _run_fish(theme_cmd, env=env, interactive=True)
    assert result.returncode == 0, result.stderr
    assert result.stderr == "", result.stderr
    assert result.stdout.splitlines() == ["cmd=174ea6", "kw=174ea6,--bold"]

    # Missing or unreadable fmind.theme is skipped cleanly without stderr errors.
    theme_file.unlink()
    missing_run = _run_fish("source dot_config/fish/conf.d/theme.fish", env=env, interactive=True)
    assert missing_run.returncode == 0, missing_run.stderr
    assert missing_run.stderr == "", missing_run.stderr

    if os.geteuid() != 0:
        theme_file.write_text("fish_color_command 174ea6\n", encoding="utf-8")
        theme_file.chmod(0o000)
        try:
            perm_run = _run_fish("source dot_config/fish/conf.d/theme.fish", env=env, interactive=True)
            assert perm_run.returncode == 0, perm_run.stderr
            assert perm_run.stderr == "", perm_run.stderr
        finally:
            theme_file.chmod(0o600)


def test_fzf_fish_sets_theme_file_only_when_present(tmp_path: Path) -> None:
    for fetched in (False, True):
        home = tmp_path / str(fetched)
        theme = home / ".config/fzf/theme.conf"
        if fetched:
            theme.parent.mkdir(parents=True)
            theme.touch()
        env = {k: v for k, v in os.environ.items() if k != "FZF_DEFAULT_OPTS_FILE"} | {"HOME": str(home)}
        res = _run_fish(
            "source dot_config/fish/conf.d/fzf.fish; set -q FZF_DEFAULT_OPTS_FILE; and echo $FZF_DEFAULT_OPTS_FILE",
            env=env,
            timeout=15,
        )
        assert res.stdout.strip() == (str(theme) if fetched else "")


def test_fish_env_exports_shell_defaults_and_non_mise_telemetry_opt_outs(tmp_path: Path) -> None:
    base_mise_env = tomllib.loads((ROOT / "dot_config/mise/config.toml").read_text(encoding="utf-8"))["env"]
    macos_mise_env = tomllib.loads((ROOT / "dot_config/mise/conf.d/macos.toml").read_text(encoding="utf-8"))["env"]
    assert "GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND" not in base_mise_env
    assert macos_mise_env == {"GOOGLE_WORKSPACE_CLI_KEYRING_BACKEND": "file"}
    assert ".config/mise/conf.d/macos.toml" in (ROOT / ".chezmoiignore").read_text(encoding="utf-8")

    env_file = ROOT / "dot_config/fish/conf.d/env.fish"
    base_env = {"HOME": str(tmp_path), "PATH": "/usr/bin:/bin"}
    baseline = _run_fish("env -0", env=base_env, timeout=10, check=True)
    sourced = _run_fish(f"source {env_file}; env -0", env=base_env, timeout=10, check=True)
    before = dict(entry.split("=", 1) for entry in baseline.stdout.split("\0") if "=" in entry)
    after = dict(entry.split("=", 1) for entry in sourced.stdout.split("\0") if "=" in entry)
    exported = {key: value for key, value in after.items() if before.get(key) != value}

    for key, expected in {
        "AGENTS_CLI_TELEMETRY": "0",
        "AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED": "true",
        "CF_SEND_TELEMETRY": "0",
        "DO_NOT_TRACK": "1",
        "EDITOR": f"{tmp_path}/.local/bin/nvim-tty",
        "PAGER": "bat",
        "XDG_CONFIG_HOME": f"{tmp_path}/.config",
    }.items():
        assert exported[key] == expected


def test_fish_env_repairs_broken_shell_and_preserves_valid_login_shell(tmp_path: Path) -> None:
    env_file = ROOT / "dot_config/fish/conf.d/env.fish"
    repaired = _run_fish(
        f"source {env_file}; printf '%s' $SHELL",
        env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin", "SHELL": str(tmp_path / "missing-fish")},
        timeout=10,
        check=True,
    )
    assert Path(repaired.stdout).is_file()
    assert os.access(repaired.stdout, os.X_OK)

    preserved = _run_fish(
        f"source {env_file}; printf '%s' $SHELL",
        env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin", "SHELL": "/bin/sh"},
        timeout=10,
        check=True,
    )
    assert preserved.stdout == "/bin/sh"


@pytest.mark.parametrize("wrapper", ["agy", "copilot", "pi"])
def test_harness_wrapper_isolates_mise_installs_and_preserves_parent_shell(tmp_path: Path, wrapper: str) -> None:
    shims = tmp_path / ".local/share/mise/shims"
    installs = tmp_path / ".local/share/mise/installs/python/3.14/bin"
    other = tmp_path / "other"
    for directory in (shims, installs, other):
        directory.mkdir(parents=True)
    wrapper_bin = other / wrapper
    wrapper_bin.write_text(
        "#!/bin/sh\n"
        'printf "PATH=%s\\n" "$PATH"\n'
        'printf "MISE_SHELL=%s\\n" "${MISE_SHELL:-unset}"\n'
        'printf "__MISE_DIFF=%s\\n" "${__MISE_DIFF:-unset}"\n'
        'printf "GIT_TERMINAL_PROMPT=%s\\n" "${GIT_TERMINAL_PROMPT:-unset}"\n'
        'printf "GH_PROMPT_DISABLED=%s\\n" "${GH_PROMPT_DISABLED:-unset}"\n'
        'printf "CLOUDSDK_CORE_DISABLE_PROMPTS=%s\\n" "${CLOUDSDK_CORE_DISABLE_PROMPTS:-unset}"\n'
        'printf "GOOGLE_WORKSPACE_CLI_CONFIG_DIR=%s\\n" "${GOOGLE_WORKSPACE_CLI_CONFIG_DIR:-unset}"\n'
        'printf "BRAIN_GWS_READONLY=%s\\n" "${BRAIN_GWS_READONLY:-unset}"\n'
        'printf "COPILOT_DISABLE_DESKTOP_NOTIFICATIONS=%s\\n" "${COPILOT_DISABLE_DESKTOP_NOTIFICATIONS:-unset}"\n'
        'printf "ARGS=%s\\n" "$*"\n',
        encoding="utf-8",
    )
    wrapper_bin.chmod(0o755)
    script = (
        f'set -gx PATH "{installs}" "{other}" "{shims}" /usr/bin /bin; '
        "set -gx MISE_SHELL fish; "
        "set -gx __MISE_DIFF eJyr; "
        f'set -gx GOOGLE_WORKSPACE_CLI_CONFIG_DIR "{tmp_path}/gws-personal"; '
        "set -gx BRAIN_GWS_READONLY require; "
        "set -p fish_function_path dot_config/fish/functions; "
        f"source dot_config/fish/functions/{wrapper}.fish; "
        f"{wrapper} --version; "
        'printf "AFTER_PATH=%s\\n" (string join : -- $PATH); '
        'printf "AFTER_MISE_SHELL=%s\\n" "$MISE_SHELL"; '
        'printf "AFTER_GWS_DIR=%s\\n" "$GOOGLE_WORKSPACE_CLI_CONFIG_DIR"; '
        'printf "AFTER_GWS_RO=%s\\n" "$BRAIN_GWS_READONLY"; '
        'printf "AFTER_COPILOT_NOTIFY=%s\\n" "$COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"\n'
    )
    result = _run_fish(
        script,
        env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin"},
        interactive=True,
        timeout=10,
        check=True,
    )
    assert result.stderr == "", result.stderr
    lines = dict(line.split("=", 1) for line in result.stdout.splitlines())
    child_path = lines["PATH"].split(":")
    assert child_path[0] == str(shims)
    assert child_path.count(str(shims)) == 1
    assert str(installs) not in child_path
    assert lines["MISE_SHELL"] == "unset"
    assert lines["__MISE_DIFF"] == "unset"
    assert lines["GIT_TERMINAL_PROMPT"] == "0"
    assert lines["GH_PROMPT_DISABLED"] == "1"
    assert lines["CLOUDSDK_CORE_DISABLE_PROMPTS"] == "1"
    assert lines["GOOGLE_WORKSPACE_CLI_CONFIG_DIR"] == "unset"
    assert lines["BRAIN_GWS_READONLY"] == "unset"
    if wrapper == "copilot":
        assert lines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] == "unset"
    assert lines["ARGS"] == "--version"
    assert str(installs) in lines["AFTER_PATH"].split(":")
    assert lines["AFTER_MISE_SHELL"] == "fish"
    assert lines["AFTER_GWS_DIR"] == str(tmp_path / "gws-personal")
    assert lines["AFTER_GWS_RO"] == "require"
    assert lines["AFTER_COPILOT_NOTIFY"] == ""

    if wrapper == "copilot":
        zellij_res = _run_fish(
            script,
            env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin", "ZELLIJ": "0"},
            interactive=True,
            timeout=10,
            check=True,
        )
        zellij_lines = dict(line.split("=", 1) for line in zellij_res.stdout.splitlines())
        assert zellij_lines["COPILOT_DISABLE_DESKTOP_NOTIFICATIONS"] == "1"
        assert zellij_lines["AFTER_COPILOT_NOTIFY"] == ""


def test_harness_wrapper_noninteractive_continues_by_default_and_execs_when_opted_in(tmp_path: Path) -> None:
    shims = tmp_path / ".local/share/mise/shims"
    other = tmp_path / "other"
    for directory in (shims, other):
        directory.mkdir(parents=True)
    wrapper_bin = other / "agy"
    wrapper_bin.write_text(
        '#!/bin/sh\nprintf "EXEC_ENV=%s\\n" "${DOT_HARNESS_EXEC:-unset}"\n',
        encoding="utf-8",
    )
    wrapper_bin.chmod(0o755)
    script = (
        f'set -gx PATH "{other}" "{shims}" /usr/bin /bin; '
        "set -p fish_function_path dot_config/fish/functions; "
        "source dot_config/fish/functions/agy.fish; "
        "agy --version; "
        'printf "AFTER=ok\\n"\n'
    )
    normal = _run_fish(script, env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin"}, timeout=10, check=True)
    assert normal.stdout.splitlines() == ["EXEC_ENV=unset", "AFTER=ok"]

    opted_in = _run_fish(
        script,
        env={"HOME": str(tmp_path), "PATH": "/usr/bin:/bin", "DOT_HARNESS_EXEC": "1"},
        timeout=10,
        check=True,
    )
    assert opted_in.stdout.splitlines() == ["EXEC_ENV=unset"]


def test_shell_secret_exports_are_retired() -> None:
    conf = ROOT / "dot_config/fish/conf.d"
    assert not any((conf / name).exists() for name in ("secrets.fish", "private_secrets.fish"))
    # Any `set` that exports (-x, -gx, -g -x, --export) a token-like name is a regression.
    export = re.compile(r"\bset\s+(?:-{1,2}\w+\s+)*?(?:-\w*x\w*|--export)\s+(?:-{1,2}\w+\s+)*\w*(TOKEN|API_KEY)")
    for script in (ROOT / "dot_config/fish").rglob("*.fish*"):
        assert not export.search(script.read_text(encoding="utf-8")), script


def test_ws_and_gwt_fish_functions_dispatch_zellij_cleanly(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    calls = tmp_path / "calls.log"

    # Stub zellij, ~/.local/bin/dot (and a decoy PATH dot to prove Graphviz cannot shadow it), and fzf.
    (bin_dir / "zellij").write_text(
        "#!/bin/sh\n"
        'if [ "$1" = "list-sessions" ]; then printf "main\\ndot\\n"; exit 0; fi\n'
        'printf "zellij:%s\\n" "$*" >> "$TEST_CALLS"\n',
        encoding="utf-8",
    )
    (bin_dir / "zellij").chmod(0o755)
    local_bin = tmp_path / ".local/bin"
    local_bin.mkdir(parents=True)
    (local_bin / "dot").write_text('#!/bin/sh\nprintf "dot:%s\\n" "$*" >> "$TEST_CALLS"\n', encoding="utf-8")
    (local_bin / "dot").chmod(0o755)
    (bin_dir / "dot").write_text("#!/bin/sh\nexit 99\n", encoding="utf-8")
    (bin_dir / "dot").chmod(0o755)
    (bin_dir / "fzf").write_text(
        '#!/bin/sh\nfor a in "$@"; do\n  case "$a" in --expect=*) printf "\\n" ;; esac\ndone\nhead -n 1\n',
        encoding="utf-8",
    )
    (bin_dir / "fzf").chmod(0o755)

    repo = tmp_path / "fmind/demo"
    repo.mkdir(parents=True)
    git_env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "Test",
        "GIT_AUTHOR_EMAIL": "test@example.com",
        "GIT_COMMITTER_NAME": "Test",
        "GIT_COMMITTER_EMAIL": "test@example.com",
    }
    subprocess.run(["git", "init", "-q", str(repo)], env=git_env, check=True, timeout=10)
    (repo / "README.md").write_text("# demo\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "README.md"], env=git_env, check=True, timeout=10)
    subprocess.run(["git", "-C", str(repo), "commit", "-q", "-m", "init"], env=git_env, check=True, timeout=10)

    env = _clean_fish_env(
        tmp_path,
        PATH=f"{bin_dir}:{os.environ['PATH']}",
        ZELLIJ="0",
        TEST_CALLS=str(calls),
        TEST_REPO=str(repo),
    )

    # ws picks the top active Zellij session and switches to it; also switches to a zoxide directory when selected.
    (bin_dir / "zoxide").write_text('#!/bin/sh\nprintf "%s\\n" "$TEST_REPO"\n', encoding="utf-8")
    (bin_dir / "zoxide").chmod(0o755)
    ws_res = _run_fish("source dot_config/fish/functions/ws.fish; ws", env=env)
    assert ws_res.returncode == 0, ws_res.stderr
    assert "zellij:action switch-session -- main" in calls.read_text(encoding="utf-8")

    calls.write_text("", encoding="utf-8")
    (bin_dir / "fzf").write_text("#!/bin/sh\ntail -n 1\n", encoding="utf-8")
    (bin_dir / "fzf").chmod(0o755)
    ws_dir_res = _run_fish("source dot_config/fish/functions/ws.fish; ws", env=env)
    assert ws_dir_res.returncode == 0, ws_dir_res.stderr
    assert f"zellij:action switch-session --cwd {repo} -- demo" in calls.read_text(encoding="utf-8")

    # ws outside Zellij attaches without `--` (zellij attach treats `--` as INITIAL_COMMAND).
    calls.write_text("", encoding="utf-8")
    outside_env = {k: v for k, v in env.items() if k != "ZELLIJ"}
    (bin_dir / "fzf").write_text("#!/bin/sh\nhead -n 1\n", encoding="utf-8")
    (bin_dir / "fzf").chmod(0o755)
    ws_attach_res = _run_fish("source dot_config/fish/functions/ws.fish; ws", env=outside_env)
    assert ws_attach_res.returncode == 0, ws_attach_res.stderr
    assert "zellij:attach main" in calls.read_text(encoding="utf-8")

    # gwt creates a sibling worktree, trusts it via ~/.local/bin/dot, and switches to its Zellij session.
    calls.write_text("", encoding="utf-8")
    gwt_res = _run_fish(
        f"source {ROOT / 'dot_config/fish/functions/gwt.fish'}; gwt feat/demo-branch",
        cwd=repo,
        env=env,
    )
    assert gwt_res.returncode == 0, gwt_res.stderr
    expected_wt = tmp_path / "fmind/demo-feat-demo-branch"
    assert expected_wt.is_dir()
    gwt_log = calls.read_text(encoding="utf-8")
    assert f"dot:trust {expected_wt}" in gwt_log
    assert f"zellij:action switch-session --cwd {expected_wt} -- demo-feat-demo-branch" in gwt_log

    gwt_bad_res = _run_fish(
        f"source {ROOT / 'dot_config/fish/functions/gwt.fish'}; gwt --unknown",
        cwd=repo,
        env=env,
    )
    assert gwt_bad_res.returncode == 2


def test_agy_exit_clears_zellij_resurrect_and_agyr_resumes_pane_or_falls_back(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    shims_dir = tmp_path / ".local/share/mise/shims"
    cache_dir = tmp_path / "cache"
    pane_dir = cache_dir / "antigravity-cli/zellij-panes/demo"
    for directory in (bin_dir, shims_dir, pane_dir):
        directory.mkdir(parents=True)
    calls_log = tmp_path / "calls.log"
    fake_agy = bin_dir / "agy"
    fake_agy.write_text(
        '#!/bin/sh\nprintf \'agy:%s\\n\' "$*" >> "$TEST_CALLS"\nexit "${FAKE_AGY_EXIT:-0}"\n',
        encoding="utf-8",
    )
    fake_agy.chmod(0o755)
    fake_zellij = bin_dir / "zellij"
    fake_zellij.write_text('#!/bin/sh\nprintf \'zellij:%s\\n\' "$*" >> "$TEST_CALLS"\n', encoding="utf-8")
    fake_zellij.chmod(0o755)

    cid4 = "9aba0b40-4544-4bdc-a846-18ec55578eb1"
    cid5 = "1414ccb7-11c9-4c5e-86e3-8dfbc5aeb291"
    pane4 = pane_dir / "4"
    pane5 = pane_dir / "5"
    pane4.write_text(f"active {cid4}\n", encoding="utf-8")
    pane5.write_text(f"active {cid5}\n", encoding="utf-8")

    raw_env = _clean_fish_env(
        tmp_path,
        PATH=f"{bin_dir}:/usr/bin:/bin",
        XDG_CACHE_HOME=str(cache_dir),
        TEST_CALLS=str(calls_log),
    )
    base_env = {k: v for k, v in raw_env.items() if k != "ANTIGRAVITY_AGENT" and not k.startswith("ZELLIJ")}

    res_exit = _run_fish(
        "set -p fish_function_path dot_config/fish/functions; agy --version",
        env={**base_env, "ZELLIJ_SESSION_NAME": "demo", "ZELLIJ_PANE_ID": "4", "FAKE_AGY_EXIT": "7"},
        timeout=10,
    )
    assert res_exit.returncode == 7
    assert pane4.read_text(encoding="utf-8") == f"idle {cid4}\n"
    assert "zellij:action set-resurrect-command -p terminal_4 --clear" in calls_log.read_text(encoding="utf-8")

    calls_log.write_text("", encoding="utf-8")
    res_agent = _run_fish(
        "set -p fish_function_path dot_config/fish/functions; agy usage",
        env={**base_env, "ZELLIJ_SESSION_NAME": "demo", "ZELLIJ_PANE_ID": "5", "ANTIGRAVITY_AGENT": "1"},
        timeout=10,
    )
    assert res_agent.returncode == 0
    assert pane5.read_text(encoding="utf-8") == f"active {cid5}\n"
    assert "zellij:" not in calls_log.read_text(encoding="utf-8")

    calls_log.write_text("", encoding="utf-8")
    res_agyr = _run_fish(
        "set -p fish_function_path dot_config/fish/functions; agyr --effort high",
        env={**base_env, "ZELLIJ_SESSION_NAME": "demo", "ZELLIJ_PANE_ID": "4"},
        timeout=10,
    )
    assert res_agyr.returncode == 0, res_agyr.stderr
    assert f"agy:--conversation {cid4} --effort high" in calls_log.read_text(encoding="utf-8")

    calls_log.write_text("", encoding="utf-8")
    res_unknown = _run_fish(
        "set -p fish_function_path dot_config/fish/functions; agyr --effort low",
        env={**base_env, "ZELLIJ_SESSION_NAME": "demo", "ZELLIJ_PANE_ID": "99"},
        timeout=10,
    )
    assert res_unknown.returncode == 0, res_unknown.stderr
    res_outside = _run_fish(
        "set -p fish_function_path dot_config/fish/functions; agyr --effort low",
        env=base_env,
        timeout=10,
    )
    assert res_outside.returncode == 0, res_outside.stderr
    assert calls_log.read_text(encoding="utf-8").splitlines().count("agy:--continue --effort low") == 2


def test_agy_aliases_cover_agentview_orchestrator_neon_helium_and_omit_carbon() -> None:
    result = _run_fish(
        "source dot_config/fish/conf.d/aliases.fish; or exit 1; abbr --show",
        interactive=True,
        timeout=10,
        check=True,
    )
    out = result.stdout
    assert "carbon" not in out.lower()
    expected = (
        ("av", "agy agentview"),
        ("avn", "agy agentview --needs-you"),
        ("aeh", "agy --model gemini-helium --effort high"),
        ("ael", "agy --model gemini-helium --effort low"),
        ("aem", "agy --model gemini-helium --effort medium"),
        ("aex", "agy --model gemini-helium --effort xhigh"),
    )
    for name, body in expected:
        assert f" {name} '{body}'" in out or f' {name} "{body}"' in out, (name, body, out)
    ao_lines = [line for line in out.splitlines() if " -- ao " in line or line.startswith("abbr -a ao ")]
    assert len(ao_lines) == 1, ao_lines
    ao = ao_lines[0]
    assert "gemini-pro-orchestrator-neon" in ao
    assert "Gemini Neon (High)" in ao
    assert "Gemini Helium (XHigh)" in ao


def test_agyp_picks_workspace_conversation_and_supports_all_flag(tmp_path: Path) -> None:
    db_dir = tmp_path / ".gemini/antigravity-cli"
    bin_dir = tmp_path / "bin"
    shims_dir = tmp_path / ".local/share/mise/shims"
    demo_dir = tmp_path / "demo"
    other_dir = tmp_path / "other"
    empty_dir = tmp_path / "empty"
    for directory in (db_dir, bin_dir, shims_dir, demo_dir, other_dir, empty_dir):
        directory.mkdir(parents=True)

    cid_demo = "11111111-1111-4111-8111-111111111111"
    cid_child = "22222222-2222-4222-8222-222222222222"
    cid_other = "33333333-3333-4333-8333-333333333333"
    db_path = db_dir / "conversation_summaries.db"
    conn = sqlite3.connect(db_path)
    conn.execute(
        "CREATE TABLE conversation_summaries ("
        "conversation_id text primary key, title text not null default '', "
        "preview text not null default '', step_count integer not null default 0, "
        "last_modified_time datetime not null, workspace_uris text not null, "
        "parent_conversation_id text not null default '')"
    )
    conn.executemany(
        "INSERT INTO conversation_summaries VALUES (?, ?, ?, ?, ?, ?, ?)",
        [
            (
                cid_demo,
                "Demo Feature",
                "Build demo\nline2",
                12,
                "2026-12-19 12:00:00+00:00",
                json.dumps([demo_dir.as_uri()]),
                "",
            ),
            (
                cid_child,
                "Child Subagent",
                "Sub",
                5,
                "2026-12-19 12:30:00+00:00",
                json.dumps([demo_dir.as_uri()]),
                cid_demo,
            ),
            (
                cid_other,
                "Other Project",
                "Fix other",
                8,
                "2026-12-19 13:00:00+00:00",
                json.dumps([other_dir.as_uri()]),
                "",
            ),
        ],
    )
    conn.commit()
    conn.close()

    calls_log = tmp_path / "calls.log"
    fzf_in = tmp_path / "fzf.in"
    fake_fzf = bin_dir / "fzf"
    fake_fzf.write_text('#!/bin/sh\ntee "$TEST_FZF_IN" | head -n 1\n', encoding="utf-8")
    fake_fzf.chmod(0o755)
    fake_agy = bin_dir / "agy"
    fake_agy.write_text('#!/bin/sh\nprintf \'agy:%s\\n\' "$*" >> "$TEST_CALLS"\n', encoding="utf-8")
    fake_agy.chmod(0o755)

    raw_env = _clean_fish_env(
        tmp_path,
        PATH=f"{bin_dir}:{os.environ['PATH']}",
        TEST_CALLS=str(calls_log),
        TEST_FZF_IN=str(fzf_in),
    )
    env = {k: v for k, v in raw_env.items() if not k.startswith("ANTIGRAVITY_") and not k.startswith("ZELLIJ")}
    fn_dir = ROOT / "dot_config/fish/functions"

    res_demo = _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; agyp", cwd=demo_dir, env=env)
    assert res_demo.returncode == 0, res_demo.stderr
    demo_feed = fzf_in.read_text(encoding="utf-8")
    assert "Demo Feature" in demo_feed
    assert "Other Project" not in demo_feed
    assert "Child Subagent" not in demo_feed
    assert f"agy:--conversation {cid_demo}" in calls_log.read_text(encoding="utf-8")

    calls_log.write_text("", encoding="utf-8")
    fzf_in.write_text("", encoding="utf-8")
    res_all = _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; agyp --all", cwd=demo_dir, env=env)
    assert res_all.returncode == 0, res_all.stderr
    all_feed = fzf_in.read_text(encoding="utf-8")
    assert "Other Project" in all_feed
    assert "Demo Feature" in all_feed
    assert f"agy:--conversation {cid_other}" in calls_log.read_text(encoding="utf-8")

    res_empty = _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; agyp", cwd=empty_dir, env=env)
    assert res_empty.returncode == 1
    assert "--all" in res_empty.stderr


def test_wr_resurrects_held_agy_panes_and_skips_watch(tmp_path: Path) -> None:
    bin_dir = tmp_path / "bin"
    shims_dir = tmp_path / ".local/share/mise/shims"
    cache_dir = tmp_path / "cache"
    ws_dir = tmp_path / "demo"
    pane_cache = cache_dir / "antigravity-cli/zellij-panes/demo"
    for directory in (bin_dir, shims_dir, cache_dir, ws_dir, pane_cache):
        directory.mkdir(parents=True)

    fake_fish = shims_dir / "fish"
    fake_fish.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    fake_fish.chmod(0o755)
    (pane_cache / "2").write_text("active 22222222-2222-4222-8222-222222222222\n", encoding="utf-8")

    panes_state = tmp_path / "panes.json"
    panes_state.write_text(
        json.dumps(
            [
                {
                    "id": 0,
                    "is_plugin": False,
                    "is_held": True,
                    "exited": False,
                    "terminal_command": "/usr/bin/mise run watch",
                    "pane_cwd": str(ws_dir),
                },
                {
                    "id": 1,
                    "is_plugin": False,
                    "is_held": True,
                    "exited": False,
                    "terminal_command": "/bin/fish -c agy --conversation 11111111-1111-4111-8111-111111111111; exec fish",
                    "pane_cwd": str(ws_dir),
                },
                {
                    "id": 2,
                    "is_plugin": False,
                    "is_held": True,
                    "exited": False,
                    "terminal_command": "/usr/local/bin/agy",
                    "pane_cwd": str(ws_dir),
                },
                {
                    "id": 3,
                    "is_plugin": False,
                    "is_held": False,
                    "exited": False,
                    "terminal_command": "/usr/local/bin/agy --conversation 33333333-3333-4333-8333-333333333333",
                    "pane_cwd": str(ws_dir),
                },
            ]
        ),
        encoding="utf-8",
    )
    calls_log = tmp_path / "calls.log"
    fake_zellij = bin_dir / "zellij"
    fake_zellij.write_text(
        "#!/usr/bin/env python3\n"
        "import json, os, sys\n"
        "args = sys.argv[1:]\n"
        "note = ' ENV_LEAK' if ('attach' in args and 'ANTIGRAVITY_AGENT' in os.environ) else ''\n"
        "with open(os.environ['TEST_CALLS'], 'a', encoding='utf-8') as f:\n"
        "    f.write(' '.join(args) + note + '\\n')\n"
        "if 'list-sessions' in args:\n"
        "    print('demo [Created 1m ago] (current)\\nalpha [Created 5m ago] (EXITED - attach to resurrect)')\n"
        "elif 'list-panes' in args:\n"
        "    print(open(os.environ['TEST_PANES_JSON'], encoding='utf-8').read())\n"
        "elif 'new-pane' in args:\n"
        "    old = int(args[args.index('--pane-id') + 1].removeprefix('terminal_'))\n"
        "    data = json.load(open(os.environ['TEST_PANES_JSON'], encoding='utf-8'))\n"
        "    data = [p for p in data if p['id'] != old] + [{'id': 100 + old, 'is_plugin': False, 'is_held': False, 'exited': False, 'terminal_command': 'replaced'}]\n"
        "    open(os.environ['TEST_PANES_JSON'], 'w', encoding='utf-8').write(json.dumps(data))\n",
        encoding="utf-8",
    )
    fake_zellij.chmod(0o755)

    env = _clean_fish_env(
        tmp_path,
        PATH=f"{bin_dir}:{os.environ['PATH']}",
        XDG_CACHE_HOME=str(cache_dir),
        ZELLIJ="0",
        ZELLIJ_SESSION_NAME="demo",
        TEST_PANES_JSON=str(panes_state),
        TEST_CALLS=str(calls_log),
    )
    fn_dir = ROOT / "dot_config/fish/functions"

    res = _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; wr", cwd=ws_dir, env=env)
    assert res.returncode == 0, res.stderr
    log = calls_log.read_text(encoding="utf-8")
    assert "new-pane --in-place --close-replaced-pane --pane-id terminal_1" in log
    assert "11111111-1111-4111-8111-111111111111" in log
    assert "set-resurrect-command -p terminal_101" in log
    assert "new-pane --in-place --close-replaced-pane --pane-id terminal_2" in log
    assert "22222222-2222-4222-8222-222222222222" in log
    assert "set-resurrect-command -p terminal_102" in log
    assert "save-session" in log
    assert "terminal_0" not in log
    assert "terminal_3" not in log

    calls_log.write_text("", encoding="utf-8")
    panes_state.write_text("[]", encoding="utf-8")
    res_alpha = _run_fish(
        f"set -p fish_function_path {shlex.quote(str(fn_dir))}; wr alpha",
        cwd=ws_dir,
        env={**env, "ANTIGRAVITY_AGENT": "1"},
    )
    assert res_alpha.returncode == 0, res_alpha.stderr
    alpha_log = calls_log.read_text(encoding="utf-8")
    assert "attach -b alpha" in alpha_log
    assert "ENV_LEAK" not in alpha_log


def test_gwd_removes_clean_worktree_switches_and_deletes_zellij_session_and_fails_closed_on_dirty(
    tmp_path: Path,
) -> None:
    bin_dir = tmp_path / "bin"
    local_bin = tmp_path / ".local/bin"
    cache_dir = tmp_path / "cache"
    repo = tmp_path / "work/demo"
    for directory in (bin_dir, local_bin, cache_dir, repo):
        directory.mkdir(parents=True)
    calls_log = tmp_path / "calls.log"
    fake_zellij = bin_dir / "zellij"
    fake_zellij.write_text('#!/bin/sh\nprintf \'zellij:%s\\n\' "$*" >> "$TEST_CALLS"\n', encoding="utf-8")
    fake_zellij.chmod(0o755)
    fake_dot = local_bin / "dot"
    fake_dot.write_text('#!/bin/sh\nprintf \'dot:%s\\n\' "$*" >> "$TEST_CALLS"\n', encoding="utf-8")
    fake_dot.chmod(0o755)

    git_env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "Test",
        "GIT_AUTHOR_EMAIL": "test@example.com",
        "GIT_COMMITTER_NAME": "Test",
        "GIT_COMMITTER_EMAIL": "test@example.com",
    }
    subprocess.run(["git", "init", "-q", str(repo)], env=git_env, check=True, timeout=10)
    (repo / "README.md").write_text("# demo\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "README.md"], env=git_env, check=True, timeout=10)
    subprocess.run(["git", "-C", str(repo), "commit", "-q", "-m", "init"], env=git_env, check=True, timeout=10)

    env = _clean_fish_env(
        tmp_path,
        PATH=f"{bin_dir}:{os.environ['PATH']}",
        XDG_CACHE_HOME=str(cache_dir),
        ZELLIJ="0",
        TEST_CALLS=str(calls_log),
    )
    fn_dir = ROOT / "dot_config/fish/functions"
    assert (
        _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; gwt feat/alpha", cwd=repo, env=env).returncode
        == 0
    )
    assert (
        _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; gwt feat/dirty", cwd=repo, env=env).returncode
        == 0
    )

    wt_alpha = tmp_path / "work/demo-feat-alpha"
    wt_dirty = tmp_path / "work/demo-feat-dirty"
    (wt_dirty / "dirty.txt").write_text("untracked\n", encoding="utf-8")

    calls_log.write_text("", encoding="utf-8")
    res_dirty = _run_fish(f"set -p fish_function_path {shlex.quote(str(fn_dir))}; gwd", cwd=wt_dirty, env=env)
    assert res_dirty.returncode != 0
    assert wt_dirty.is_dir()
    assert "delete-session" not in calls_log.read_text(encoding="utf-8")

    pane_cache = cache_dir / "antigravity-cli/zellij-panes/demo-feat-alpha/0"
    pane_cache.parent.mkdir(parents=True)
    pane_cache.write_text("active 11111111-1111-4111-8111-111111111111\n", encoding="utf-8")
    calls_log.write_text("", encoding="utf-8")
    res_alpha = _run_fish(
        f"set -p fish_function_path {shlex.quote(str(fn_dir))}; gwd",
        cwd=wt_alpha,
        env={**env, "ZELLIJ_SESSION_NAME": "demo-feat-alpha"},
    )
    assert res_alpha.returncode == 0, res_alpha.stderr
    assert not wt_alpha.exists()
    assert not pane_cache.parent.exists()
    alpha_lines = calls_log.read_text(encoding="utf-8").splitlines()
    switch_idx = next(
        i for i, line in enumerate(alpha_lines) if f"zellij:action switch-session --cwd {repo} -- demo" in line
    )
    delete_idx = next(
        i for i, line in enumerate(alpha_lines) if "zellij:delete-session --force demo-feat-alpha" in line
    )
    assert switch_idx < delete_idx

    res_main = _run_fish(
        f"set -p fish_function_path {shlex.quote(str(fn_dir))}; gwd {shlex.quote(str(repo))}",
        cwd=repo,
        env=env,
    )
    assert res_main.returncode == 1
    assert repo.is_dir()
