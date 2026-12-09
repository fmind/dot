from __future__ import annotations

import io
import json
from collections.abc import Sequence
from pathlib import Path
from typing import Any

import pytest

from fmind_dot import auth as auth_module
from fmind_dot import auth_probes as auth_probes_module
from fmind_dot.cli import app
from fmind_dot.config import AuthConfig, Config
from fmind_dot.errors import DotError, UsageError
from fmind_dot.process import CommandResult, Runner
from fmind_dot.state import State
from tests.fakes import CliRunner, ScriptedRunner, TerminalIO, buf, make_state

GH_OK = {"active": True, "state": "success", "scopes": ", ".join(auth_module.GITHUB_SCOPES)}


def _gh_runner(*entries: list[dict[str, Any]]) -> ScriptedRunner:
    if len(entries) == 1:
        payload = json.dumps({"hosts": {"github.com": entries[0]}})
        return ScriptedRunner({"gh"}, run=lambda *_a: CommandResult(payload, "", 0))
    seq = [CommandResult(json.dumps({"hosts": {"github.com": e}}), "", 0) for e in entries]
    return ScriptedRunner({"gh"}, responses={tuple(auth_probes_module.GITHUB_STATUS): seq})


def _gws_runner(*payloads: dict[str, Any]) -> ScriptedRunner:
    if len(payloads) == 1:
        text = json.dumps(payloads[0])
        return ScriptedRunner({"gws"}, run=lambda *_a: CommandResult(text, "", 0))
    seq = [CommandResult(json.dumps(p), "", 0) for p in payloads]
    return ScriptedRunner({"gws"}, responses={("gws", "auth", "status"): seq})


def test_github_login_flows(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))

    st_dry = make_state(ScriptedRunner({"gh"}))
    auth_module.login_github(st_dry, dry_run=True, grants=["write:ssh_signing_key"])
    dry_out = buf(st_dry.stdout)
    assert "--web --clipboard" in dry_out
    assert "gh auth refresh" in dry_out
    assert "--remove-scopes admin:enterprise" in dry_out
    assert "delete_repo" not in dry_out
    with pytest.raises(UsageError, match="forbidden by security policy"):
        auth_module.login_github(make_state(ScriptedRunner({"gh"})), dry_run=True, grants=["admin:enterprise"])

    monkeypatch.setenv("GH_TOKEN", "tok")
    with pytest.raises(DotError, match="environment token"):
        auth_module.login_github(make_state(ScriptedRunner({"gh"})), force=True)
    monkeypatch.delenv("GH_TOKEN")

    gh_runner = _gh_runner([], [GH_OK])
    auth_module.login_github(make_state(gh_runner))
    interactive = [c for c in gh_runner.calls if c[1:3] == ["auth", "login"]]
    assert len(interactive) == 1
    assert "--web" in interactive[0]
    assert "--clipboard" in interactive[0]

    entry_dirty = {**GH_OK, "scopes": ", ".join([*auth_module.GITHUB_SCOPES, "delete_repo"])}
    dirty_runner = _gh_runner([], [entry_dirty], [GH_OK])
    auth_module.login_github(make_state(dirty_runner))
    assert any(c[:3] == ["gh", "auth", "refresh"] and "--remove-scopes" in c for c in dirty_runner.calls)

    st_ready = make_state(_gh_runner([GH_OK]))
    auth_module.login_github(st_ready)
    assert "already authenticated" in buf(st_ready.stderr)

    # Plaintext warning prints on non-headless hosts.yml and stays silent on headless GCE 0600 hosts.yml.
    hosts_file = tmp_path / "hosts.yml"
    hosts_file.write_text("github.com:\n", encoding="utf-8")
    hosts_file.chmod(0o600)
    plaintext_entry = {**GH_OK, "tokenSource": str(hosts_file)}
    for gce, headless, expect_warn in ((False, False, True), (True, True, False)):
        with monkeypatch.context() as mp:
            mp.setattr(auth_probes_module, "is_gce_vm", lambda v=gce: v)
            mp.setattr(auth_probes_module, "is_headless_ssh", lambda v=headless: v)
            st = make_state(_gh_runner([plaintext_entry]))
            auth_module.login_github(st)
            assert ("plaintext hosts.yml" in buf(st.stderr)) is expect_warn

    with pytest.raises(DotError, match="did not satisfy"):
        auth_module.login_github(make_state(_gh_runner([])))

    grant_entry = {**GH_OK, "scopes": ", ".join([*auth_module.GITHUB_SCOPES, "write:ssh_signing_key"])}
    st_grant = make_state(_gh_runner([grant_entry]))
    auth_module.login_github(st_grant, force=True, grants=["write:ssh_signing_key"])
    assert "One-off GitHub scopes granted" in buf(st_grant.stderr)


def test_gcp_login_flows(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))

    st_dry = make_state()
    auth_module.login_gcp(st_dry, dry_run=True)
    assert "application-default login" in buf(st_dry.stdout)

    with monkeypatch.context() as mp:
        mp.setenv("SSH_TTY", "/dev/pts/0")
        st_ssh = make_state()
        auth_module.login_gcp(st_ssh, dry_run=True)
        assert buf(st_ssh.stdout).count("--no-launch-browser") == 2

    gcp_runner = ScriptedRunner(
        {"gcloud"},
        responses={
            ("gcloud", "auth", "print-access-token"): [
                CommandResult("", "Reauthentication", 1),
                CommandResult("t\n", "", 0),
            ]
        },
    )
    auth_module.login_gcp(make_state(gcp_runner))
    assert any("login" in c for c in gcp_runner.calls)

    st_ok = make_state(ScriptedRunner({"gcloud"}, run=lambda *_a: CommandResult("tok\n", "", 0)))
    auth_module.login_gcp(st_ok)
    assert "already provide usable" in buf(st_ok.stderr)

    adc_key = tuple(auth_module.adc_cmd("print-access-token"))
    adc_runner = ScriptedRunner(
        {"gcloud"},
        responses={
            ("gcloud", "auth", "print-access-token"): [CommandResult("t\n", "", 0), CommandResult("t\n", "", 0)],
            adc_key: [CommandResult("", "Reauthentication", 1), CommandResult("t\n", "", 0)],
        },
    )
    auth_module.login_gcp(make_state(adc_runner))
    assert any("application-default" in c and "login" in c for c in adc_runner.calls)

    gcp_fail = ScriptedRunner(
        {"gcloud"},
        run=lambda cmd, *_a: (
            CommandResult("", "Reauthentication", 1) if "print-access-token" in cmd else CommandResult("", "", 0)
        ),
    )
    with pytest.raises(DotError, match="did not provide usable CLI and ADC"):
        auth_module.login_gcp(make_state(gcp_fail))


def test_workspace_login_flows(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.delenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", raising=False)
    gws_dir = tmp_path / ".config/gws"
    gws_dir.mkdir(parents=True)
    gws_dir.chmod(0o755)
    (gws_dir / "token_cache.json").write_text("{}", encoding="utf-8")
    creds = gws_dir / "credentials.enc"
    creds.write_text("enc", encoding="utf-8")
    creds.chmod(0o644)
    outside = tmp_path / "outside"
    outside.write_text("x", encoding="utf-8")
    outside.chmod(0o644)
    (gws_dir / "link.enc").symlink_to(outside)

    cfg = Config(auth=AuthConfig(login=["gcp", "workspace"]))
    scopes = list(cfg.auth.workspace.scopes)

    # Dry-run prints gws auth login without executing.
    st_dry = make_state(config=cfg)
    auth_module.login_workspace(st_dry, dry_run=True)
    assert "gws auth login --scopes" in buf(st_dry.stdout)

    # Login with one-off grant unlinks token cache, tightens recreated token_cache.json after status,
    # leaves symlinks untouched, and warns on stderr.
    write_only = gws_dir / "write_only.key"
    write_only.write_text("k", encoding="utf-8")
    write_only.chmod(0o244)
    status_calls = iter(
        [
            {"token_valid": False},
            {"token_valid": True, "scopes": [*scopes, "https://www.googleapis.com/auth/youtube.readonly"]},
        ]
    )

    def _gws_with_recreated_cache(cmd: list[str], *_a: object) -> CommandResult:
        if cmd[:3] == ["gws", "auth", "status"]:
            payload = next(status_calls)
            if payload.get("token_valid"):
                # Simulate gws recreating token_cache.json with loose umask during status probe.
                refreshed = gws_dir / "token_cache.json"
                refreshed.write_text('{"access_token":"t"}\n', encoding="utf-8")
                refreshed.chmod(0o644)
            return CommandResult(json.dumps(payload), "", 0)
        return CommandResult("", "", 1)

    runner = ScriptedRunner({"gws"}, run=_gws_with_recreated_cache)
    st = make_state(runner, cfg)
    auth_module.login_workspace(st, grants=["youtube.readonly"])
    assert (gws_dir / "token_cache.json").stat().st_mode & 0o777 == 0o600
    assert gws_dir.stat().st_mode & 0o777 == 0o700
    assert creds.stat().st_mode & 0o777 == 0o600
    assert write_only.stat().st_mode & 0o777 == 0o600
    assert outside.stat().st_mode & 0o777 == 0o644
    assert "One-off Workspace scopes" in buf(st.stderr)
    assert "could not tighten Workspace credential permissions" in buf(st.stderr)

    # Already authenticated short-circuits without interactive login.
    ready_runner = _gws_runner({"token_valid": True, "scopes": scopes})
    st_ready = make_state(ready_runner, cfg)
    auth_module.login_workspace(st_ready)
    assert ready_runner.calls == [["gws", "auth", "status"]]
    assert "already authenticated" in buf(st_ready.stderr)

    # External env credentials fail closed.
    monkeypatch.setenv("GOOGLE_WORKSPACE_CLI_TOKEN", "ext-tok")
    with pytest.raises(DotError, match="external Workspace credentials"):
        auth_module.login_workspace(make_state(ready_runner, cfg))
    monkeypatch.delenv("GOOGLE_WORKSPACE_CLI_TOKEN")

    # Scope limit and failed post-login verification fail closed.
    monkeypatch.setattr(auth_module, "WORKSPACE_SCOPE_LIMIT", 1)
    with pytest.raises(DotError, match="scope limit"):
        auth_module.login_workspace(make_state(config=cfg))
    monkeypatch.setattr(auth_module, "WORKSPACE_SCOPE_LIMIT", 50)

    with pytest.raises(DotError, match="did not satisfy"):
        auth_module.login_workspace(make_state(_gws_runner({"token_valid": False}), cfg))

    # Headless SSH prints curl redirect guidance before interactive login.
    with monkeypatch.context() as mp:
        mp.setenv("SSH_TTY", "/dev/pts/0")
        st_ssh = make_state(_gws_runner({"token_valid": False}, {"token_valid": True, "scopes": scopes}), cfg)
        auth_module.login_workspace(st_ssh)
        assert "Headless SSH detected" in buf(st_ssh.stderr)


@pytest.mark.parametrize(
    ("grant", "match"),
    [
        ("cloud-platform", "forbidden by security policy"),
        ("https://mail.google.com", "forbidden by security policy"),
        ("HTTPS://MAIL.GOOGLE.COM/", "forbidden by security policy"),
        ("", "invalid scope"),
        ("/", "invalid scope"),
        ("-bad", "invalid scope"),
        ("https://www.googleapis.com/auth/", "invalid scope"),
    ],
)
def test_workspace_grant_validation(grant: str, match: str) -> None:
    with pytest.raises(UsageError, match=match):
        auth_module.login_workspace(make_state(ScriptedRunner({"gws"})), dry_run=True, grants=[grant])


@pytest.mark.parametrize(
    ("argv", "expected_err"),
    [
        (["login", "--force", "gcp", "--check"], "--check cannot be combined"),
        (["login", "gcp", "--check", "--force"], "--check cannot be combined"),
        (["login", "github", "--check", "--grant", "repo"], "--check cannot be combined with --grant"),
        (["login", "workspace", "--check", "--grant", "drive.readonly"], "--check cannot be combined with --grant"),
    ],
)
def test_login_cli_flag_conflicts(argv: Sequence[str], expected_err: str, monkeypatch: pytest.MonkeyPatch) -> None:
    cfg = Config(auth=AuthConfig(login=["gcp", "workspace"]))
    monkeypatch.setattr("fmind_dot.state.State.config", cfg)
    res = CliRunner().invoke(app, argv)
    assert res.exit_code == 2
    assert expected_err in res.stderr


def test_check_logins_machine_and_cli_entry(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    cfg = Config(auth=AuthConfig(login=["gcp", "workspace"]))

    with pytest.raises(UsageError, match="invalid scope"):
        auth_module.one_off_scopes(["not valid!"], [])

    st_chk = make_state(ScriptedRunner({"gh", "gcloud", "gws"}, run=lambda *_a: CommandResult("", "bad", 1)), cfg)
    with pytest.raises(SystemExit):
        auth_module.login_machine(st_chk, force=False, dry_run=False, check=True)
    assert "login needed" in buf(st_chk.stdout) or "unknown" in buf(st_chk.stdout)

    seen_force: list[bool] = []
    with monkeypatch.context() as mp:
        mp.setattr(auth_module, "login_gcp", lambda _s, *, force=False, **_k: seen_force.append(force))
        mp.setattr(auth_module, "login_workspace", lambda *_a, **_k: None)
        auth_module.login_machine(
            make_state(ScriptedRunner({"gcloud", "gws"}), cfg), force=True, dry_run=False, check=False
        )
    assert seen_force == [True]

    assert auth_module.provider_ready(make_state(_gh_runner([GH_OK])), "github") is True
    st_ready = make_state(_gh_runner([GH_OK]))
    auth_module.check_logins(st_ready, ["github"], "dot login", force=False, dry_run=False)
    assert "github: ready" in buf(st_ready.stdout)

    cfg_gh = Config(auth=AuthConfig(login=["github"]))
    st_lm = make_state(_gh_runner([GH_OK]), cfg_gh)
    auth_module.login_machine(st_lm, force=False, dry_run=False, check=True)
    auth_module.login_machine(st_lm, force=False, dry_run=True, check=False)
    assert "gh auth login" in buf(st_lm.stdout)

    with monkeypatch.context() as mp:
        mp.setattr("fmind_dot.state.State.config", cfg)
        mp.setattr(
            "fmind_dot.state.State",
            lambda **_kw: State(runner=ScriptedRunner({"gcloud"}, run=lambda *_a: CommandResult("tok\n", "", 0))),
        )
        assert CliRunner().invoke(app, ["login", "--check", "gcp"]).exit_code == 0
        assert "gcloud auth login" in CliRunner().invoke(app, ["login", "--force", "gcp", "--dry-run"]).stdout

    monkeypatch.setattr("fmind_dot.state.State.config", cfg_gh)
    res = CliRunner().invoke(app, ["login", "github", "--dry-run"])
    assert res.exit_code == 0
    assert "gh auth login" in res.stdout


def test_non_tty_interactive_login_guards(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    non_tty_runner = Runner()
    monkeypatch.setattr(non_tty_runner, "which", lambda cmd: Path("/bin") / cmd)

    for stdin_s, stdout_s in (
        (io.StringIO(), io.StringIO()),
        (io.StringIO(), TerminalIO()),
        (TerminalIO(), io.StringIO()),
    ):
        st = State(runner=non_tty_runner, stdin=stdin_s, stdout=stdout_s, stderr=io.StringIO())
        with pytest.raises(DotError, match="requires a terminal"):
            auth_module.execute(st, ["gh", "auth", "login"])

    tty_calls: list[list[str]] = []
    monkeypatch.setattr(non_tty_runner, "interactive", lambda args, **_k: (tty_calls.append(list(args)), 0)[1])
    auth_module.execute(
        State(runner=non_tty_runner, stdin=TerminalIO(), stdout=TerminalIO(), stderr=io.StringIO()),
        ["gh", "auth", "login"],
    )
    assert tty_calls == [["gh", "auth", "login"]]

    # Non-TTY headless Workspace login fails closed BEFORE printing SSH curl instructions.
    cfg_ws = Config(auth=AuthConfig(login=["workspace"]))
    monkeypatch.setattr(
        non_tty_runner, "run", lambda *_a, **_k: CommandResult(json.dumps({"token_valid": False}), "", 0)
    )
    with monkeypatch.context() as mp:
        mp.setenv("SSH_TTY", "/dev/pts/0")
        st_ws = make_state(non_tty_runner, cfg_ws)
        with pytest.raises(DotError, match="requires a terminal"):
            auth_module.login_workspace(st_ws)
        assert "Headless SSH detected" not in buf(st_ws.stderr)

    # --dry-run and --check continue to work without a TTY.
    dry_st = make_state(non_tty_runner, cfg_ws)
    auth_module.login_workspace(dry_st, dry_run=True)
    assert "gws auth login" in buf(dry_st.stdout)
    with pytest.raises(SystemExit) as chk_exit:
        auth_module.check_logins(
            make_state(non_tty_runner, cfg_ws), ["workspace"], "dot login workspace", force=False, dry_run=False
        )
    assert chk_exit.value.code == 1
