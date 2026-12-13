from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path
from types import SimpleNamespace

import pytest

from fmind_dot import auth as auth_module
from fmind_dot import system as system_module
from fmind_dot.cli import app
from fmind_dot.config import AuthConfig, Config
from fmind_dot.errors import CommandTimeoutError, DotError
from fmind_dot.process import CommandResult
from fmind_dot.state import State
from fmind_dot.system import available_memory_bytes, headroom_results, run_doctor
from tests.fakes import CliRunner, ScriptedRunner, doctor_sections, make_state


def _setup_healthy_agents(tmp_path: Path) -> Path:
    shared = tmp_path / ".agents/skills"
    (shared / "s").mkdir(parents=True, exist_ok=True)
    (shared / "s/SKILL.md").write_text("---\nname: s\ndescription: s\nlicense: MIT\n---\n", encoding="utf-8")
    (tmp_path / ".agents/AGENTS.md").write_text("# P\n", encoding="utf-8")
    for persona_path, skills_path in system_module._AGENT_HOSTS.values():
        pp = system_module.expand_path(persona_path)
        pp.parent.mkdir(parents=True, exist_ok=True)
        if not pp.exists() and not pp.is_symlink():
            pp.symlink_to(tmp_path / ".agents/AGENTS.md")
        if skills_path:
            sp = system_module.expand_path(skills_path)
            sp.parent.mkdir(parents=True, exist_ok=True)
            if not sp.exists() and not sp.is_symlink():
                sp.symlink_to(shared)
    for rev_dir, rev_glob in system_module._AGENT_REVIEWERS.values():
        rd = system_module.expand_path(rev_dir)
        rd.mkdir(parents=True, exist_ok=True)
        (rd / rev_glob.replace("*", "code")).write_text("---\nname: fmind-review-code\n---\n", encoding="utf-8")
    return shared


def test_secrets_tools_docker_and_install_checks(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git", "broken", "missing", "timed"))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ("~/.ssh/id_ed25519_signing", "~/.private.env"))
    (tmp_path / ".ssh").mkdir()
    key = tmp_path / ".ssh/id_ed25519_signing"
    key.write_text("k", encoding="utf-8")
    key.chmod(0o644)
    (tmp_path / ".private.fish").symlink_to(tmp_path / "outside")
    pi_agent = tmp_path / ".pi/agent"
    pi_agent.mkdir(parents=True)
    pi_auth = pi_agent / "auth.json"
    pi_auth.write_text("{}\n", encoding="utf-8")
    pi_auth.chmod(0o644)

    def fake_run(cmd: list[str], *_a: object) -> CommandResult:
        name = Path(cmd[0]).name
        if name == "timed":
            raise CommandTimeoutError("timed")
        if name == "broken":
            return CommandResult("", "err", 1)
        if name == "docker":
            return CommandResult("", "stopped", 1)
        if cmd[:2] == ["chezmoi", "source-path"]:
            return CommandResult(str(tmp_path / "src") + "\n", "", 0)
        return CommandResult("ok\n", "", 0)

    src = tmp_path / "src/dot"
    (src / "src/fmind_dot").mkdir(parents=True)
    (src / "src/fmind_dot/__init__.py").write_text('__version__ = "1.0.0"\n', encoding="utf-8")
    (src / "pyproject.toml").write_text('[project]\nversion = "0.0.0"\n', encoding="utf-8")
    installed_pkg = tmp_path / "site-packages/fmind_dot"
    installed_pkg.mkdir(parents=True)
    (installed_pkg / "__init__.py").write_text('__version__ = "1.0.0"\n', encoding="utf-8")
    monkeypatch.setattr(system_module, "PACKAGE_DIRECTORY", installed_pkg)
    monkeypatch.setattr(system_module, "__version__", "1.0.0")
    st = make_state(ScriptedRunner({"git", "broken", "timed", "docker", "chezmoi"}, run=fake_run))
    sec = doctor_sections(run_doctor(st, fix=True, deep=True))
    assert key.stat().st_mode & 0o777 == 0o600
    assert pi_auth.stat().st_mode & 0o777 == 0o600
    assert {r["name"]: r["status"] for r in sec["secrets"]}["~/.ssh/id_ed25519_signing.pub"] == "warn"
    assert {r["name"]: r["status"] for r in sec["secrets"]}["~/.private.fish"] == "fail"
    assert {r["name"]: r["status"] for r in sec["secrets"]}["~/.pi/agent/auth.json"] == "pass"
    assert {r["name"]: r["status"] for r in sec["tools"]} == {
        "git": "pass",
        "broken": "fail",
        "missing": "fail",
        "timed": "fail",
    }
    assert sec["docker"][0]["status"] == "warn"
    assert sec["install"][0]["condition"] == "stale"

    (src / "pyproject.toml").write_text('[project]\nversion = "1.0.0"\n', encoding="utf-8")
    assert system_module._install_results(st)[0].status == "pass"

    # Unversioned source edit is caught even when project.version still matches.
    (src / "src/fmind_dot/__init__.py").write_text('__version__ = "1.0.0"\n# local edit\n', encoding="utf-8")
    unversioned = system_module._install_results(st)[0]
    assert unversioned.status == "fail"
    assert unversioned.condition == "stale"
    assert "mise run deploy" in unversioned.details

    # _inspect_secret edge cases
    secret_file = tmp_path / "sec"
    secret_file.write_text("k", encoding="utf-8")
    secret_file.chmod(0o644)
    assert system_module._inspect_secret(str(secret_file), fix=False).status == "fail"
    secret_file.chmod(0o600)
    assert system_module._inspect_secret(str(secret_file), fix=False).status == "pass"
    with monkeypatch.context() as mp:
        mp.setattr(os, "getuid", lambda: 99999)
        assert "not owned" in system_module._inspect_secret(str(secret_file), fix=False).details
    with monkeypatch.context() as mp:
        mp.setattr(Path, "lstat", lambda _self: (_ for _ in ()).throw(PermissionError("denied")))
        assert "unable to inspect" in system_module._inspect_secret(str(secret_file), fix=False).details
    secret_file.chmod(0o644)
    with monkeypatch.context() as mp:
        mp.setattr(os, "fchmod", lambda *_a: (_ for _ in ()).throw(PermissionError("ro")))
        assert "repair failed" in system_module._inspect_secret(str(secret_file), fix=True).details
    fchmod_calls: list[int] = []
    with monkeypatch.context() as mp:
        mp.setattr(os, "fstat", lambda _fd: SimpleNamespace(st_mode=0o040755, st_uid=os.getuid()))
        mp.setattr(os, "fchmod", lambda fd, _m: fchmod_calls.append(fd))
        assert "not a regular file" in system_module._inspect_secret(str(secret_file), fix=True).details
        assert fchmod_calls == []
    with monkeypatch.context() as mp:
        mp.setattr(os, "fstat", lambda _fd: SimpleNamespace(st_mode=0o100644, st_uid=99999))
        mp.setattr(os, "fchmod", lambda fd, _m: fchmod_calls.append(fd))
        assert "not owned" in system_module._inspect_secret(str(secret_file), fix=True).details
        assert fchmod_calls == []
    if os.geteuid() != 0:
        secret_file.chmod(0o244)
        repaired = system_module._inspect_secret(str(secret_file), fix=True)
        assert repaired.status == "pass"
        assert secret_file.stat().st_mode & 0o777 == 0o600

    # _probe OSError and _docker_results timeout
    err_runner = ScriptedRunner(
        {"docker", "gh"},
        run=lambda cmd, *_a: (_ for _ in ()).throw(CommandTimeoutError("t") if cmd[0] == "docker" else OSError("io")),
    )
    st_err = make_state(err_runner)
    assert system_module._probe(st_err, ["gh"]) == "failed"
    assert system_module._docker_results(st_err)[0].status == "fail"

    # _install_results branches
    st_chez_bad = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult("", "err", 1)))
    assert system_module._install_results(st_chez_bad)[0].status == "warn"
    non_dot = tmp_path / "non_dot"
    non_dot.mkdir()
    st_nondot = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult(str(non_dot), "", 0)))
    assert system_module._install_results(st_nondot)[0].status == "skip"
    src_dot = tmp_path / "src_dot"
    (src_dot / "dot/src/fmind_dot").mkdir(parents=True)
    (src_dot / "dot/pyproject.toml").write_text("[bad toml", encoding="utf-8")
    st_srcdot = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult(str(src_dot), "", 0)))
    with monkeypatch.context() as mp:
        mp.setattr(system_module, "PACKAGE_DIRECTORY", src_dot / "dot/src/fmind_dot")
        assert "source checkout" in system_module._install_results(st_srcdot)[0].details
    with monkeypatch.context() as mp:
        mp.setattr(system_module, "PACKAGE_DIRECTORY", tmp_path / "site/fmind_dot")
        assert system_module._install_results(st_srcdot)[0].status == "fail"


def test_available_memory_bytes_and_headroom_results(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    mem = tmp_path / "meminfo"
    mem.write_text("MemTotal: 1000 kB\nMemAvailable: 8388608 kB\n", encoding="utf-8")
    assert available_memory_bytes(mem) == 8388608 * 1024

    bad_mem = tmp_path / "bad_mem"
    bad_mem.write_text("MemAvailable: bad\n", encoding="utf-8")
    assert available_memory_bytes(bad_mem) is None

    vm_stat_out = (
        "Mach Virtual Memory Statistics: (page size of 16384 bytes)\n"
        "Pages free:                                1000.\n"
        "Pages active:                             50000.\n"
        "Pages inactive:                           20000.\n"
        "Pages speculative:                          500.\n"
    )
    with monkeypatch.context() as mp:
        mp.setattr(sys, "platform", "darwin")
        mp.setattr(subprocess, "run", lambda *_a, **_k: subprocess.CompletedProcess(["vm_stat"], 0, vm_stat_out, ""))
        assert available_memory_bytes() == (1000 + 20000 + 500) * 16384
        mp.setattr(subprocess, "run", lambda *_a, **_k: subprocess.CompletedProcess(["vm_stat"], 1, "", "err"))
        assert available_memory_bytes() is None
        mp.setattr(subprocess, "run", lambda *_a, **_k: subprocess.CompletedProcess(["vm_stat"], 0, "unexpected\n", ""))
        assert available_memory_bytes() is None
        mp.setattr(subprocess, "run", lambda *_a, **_k: (_ for _ in ()).throw(OSError("missing")))
        assert available_memory_bytes() is None

    with monkeypatch.context() as mp:
        mp.setattr(sys, "platform", "win32")
        assert available_memory_bytes() is None

    hr = headroom_results([tmp_path, tmp_path / "missing"], memory=512 * 1024**2)
    assert {r.name: r.status for r in hr}["memory"] == "fail"

    with monkeypatch.context() as mp:
        mp.setattr(system_module, "available_memory_bytes", lambda: None)
        mp.setattr(shutil, "disk_usage", lambda _p: (_ for _ in ()).throw(OSError("no disk")))
        hr_warn = headroom_results([tmp_path])
        assert {r.name: r.status for r in hr_warn} == {"disk": "warn", "memory": "warn"}

    with monkeypatch.context() as mp:
        mp.setattr(Path, "resolve", lambda _self: (_ for _ in ()).throw(OSError("loop")))
        hr_res = headroom_results([tmp_path], memory=8 * 1024**3)
        assert hr_res[0].status == "warn"


def test_doctor_agents_discovery(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git",))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    _setup_healthy_agents(tmp_path)

    st = make_state(ScriptedRunner({"git"}, run=lambda *_a: CommandResult("ok\n", "", 0)))
    sec = doctor_sections(run_doctor(st, fix=False))
    assert {a["name"] for a in sec["agents"]} == {"agy", "copilot", "pi"}
    assert all(a["status"] == "pass" for a in sec["agents"])

    copilot_persona = system_module.expand_path(system_module._AGENT_HOSTS["copilot"][0])
    copilot_persona.unlink()
    broken_agents = {a["name"]: a for a in doctor_sections(run_doctor(st, fix=False))["agents"]}
    assert broken_agents["copilot"]["status"] == "fail"
    assert broken_agents["copilot"]["condition"] == "broken"
    assert broken_agents["agy"]["status"] == "pass"
    copilot_persona.symlink_to(tmp_path / ".agents/AGENTS.md")

    copilot_rev = system_module.expand_path(system_module._AGENT_REVIEWERS["copilot"][0])
    sample_rev = copilot_rev / "fmind-review-code.agent.md"
    sample_rev.unlink()
    missing_rev = {a["name"]: a for a in doctor_sections(run_doctor(st, fix=False))["agents"]}
    assert missing_rev["copilot"]["status"] == "fail"
    assert missing_rev["copilot"]["condition"] == "broken"
    assert "reviewers" in missing_rev["copilot"]["details"]
    sample_rev.write_text("---\nname: fmind-review-code\n---\n", encoding="utf-8")


def test_doctor_deep_auth_checks(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    from fmind_dot import auth_probes as auth_probes_module

    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git",))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    _setup_healthy_agents(tmp_path)

    def auth_run(cmd: list[str], *_a: object) -> CommandResult:
        if cmd[0] == "gh":
            return CommandResult(
                json.dumps(
                    {
                        "hosts": {
                            "github.com": [
                                {
                                    "active": True,
                                    "state": "success",
                                    "scopes": ", ".join(auth_module.GITHUB_SCOPES),
                                    "tokenSource": "/x/hosts.yml",
                                }
                            ]
                        }
                    }
                ),
                "",
                0,
            )
        if cmd[0] == "gcloud" and "application-default" in cmd:
            raise CommandTimeoutError("timeout")
        if cmd[0] == "gcloud":
            return CommandResult("tok\n", "", 0)
        return CommandResult("ok\n", "", 0)

    cfg = Config(auth=AuthConfig(login=["github", "gcp"]))
    st = make_state(ScriptedRunner({"git", "gh", "gcloud"}, run=auth_run), cfg)
    sec = doctor_sections(run_doctor(st, fix=False, deep=True))
    assert {r["name"]: r["status"] for r in sec["auth"]} == {
        "gh": "warn",
        "gcloud": "pass",
        "gcloud-adc": "fail",
        "gws": "skip",
    }

    # Lingering removable scope fails doctor --deep, matching dot login --check (reconcile=True).
    lingering_payload = json.dumps(
        {
            "hosts": {
                "github.com": [
                    {
                        "active": True,
                        "state": "success",
                        "scopes": ", ".join([*auth_module.GITHUB_SCOPES, "write:ssh_signing_key"]),
                        "tokenSource": "keyring",
                    }
                ]
            }
        }
    )
    st_lingering = make_state(
        ScriptedRunner({"gh"}, run=lambda *_a: CommandResult(lingering_payload, "", 0)),
        Config(auth=AuthConfig(login=["github"])),
    )
    assert next(r for r in system_module._auth_results(st_lingering) if r.name == "gh").status == "fail"

    # doctor --deep checks Workspace OAuth token and scope readiness.
    cfg_ws = Config(auth=AuthConfig(login=["workspace"]))
    ws_ok = json.dumps({"token_valid": True, "scopes": list(cfg_ws.auth.workspace.scopes)})
    ws_bad = json.dumps({"token_valid": False, "scopes": []})
    for payload, expected in ((ws_ok, "pass"), (ws_bad, "fail")):
        st_ws = make_state(ScriptedRunner({"gws"}, run=lambda *_a, p=payload: CommandResult(p, "", 0)), cfg_ws)
        assert next(r for r in system_module._auth_results(st_ws) if r.name == "gws").status == expected

    cfg_all = Config(auth=AuthConfig(login=["github", "gcp", "workspace"]))
    st_auth_fail = make_state(
        ScriptedRunner({"gh", "gcloud"}, run=lambda *_a: CommandResult(json.dumps({"hosts": {}}), "", 0)), cfg_all
    )
    monkeypatch.setattr(auth_probes_module, "github_ready", lambda *_a, **_kw: False)
    monkeypatch.setattr(auth_probes_module, "gcloud_ready", lambda *_a, **_kw: (_ for _ in ()).throw(DotError("boom")))
    monkeypatch.setattr(auth_probes_module, "adc_ready", lambda *_a, **_kw: True)
    auth_map = {r.name: r.status for r in system_module._auth_results(st_auth_fail)}
    assert auth_map == {"gh": "fail", "gcloud": "fail", "gcloud-adc": "pass", "gws": "skip"}

    monkeypatch.setattr(auth_probes_module, "github_ready", lambda *_a, **_kw: True)
    monkeypatch.setattr(auth_probes_module, "github_token_plaintext", lambda _e: False)
    assert next(r for r in system_module._auth_results(st_auth_fail) if r.name == "gh").status == "pass"

    monkeypatch.setattr(auth_probes_module, "github_token_plaintext", lambda _e: True)
    monkeypatch.setattr(auth_probes_module, "github_plaintext_headless_ok", lambda _e: True)
    gh_headless = next(r for r in system_module._auth_results(st_auth_fail) if r.name == "gh")
    assert gh_headless.status == "pass"
    assert "headless" in gh_headless.details


def test_doctor_quiet_and_headroom_modes(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git", "missing"))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    _setup_healthy_agents(tmp_path)

    monkeypatch.setattr(
        "fmind_dot.state.State",
        lambda **_kw: State(runner=ScriptedRunner({"git"}, run=lambda *_a: CommandResult("ok\n", "", 0))),
    )
    monkeypatch.setattr(shutil, "disk_usage", lambda _p: SimpleNamespace(free=200 * 1024**3))
    monkeypatch.setattr(system_module, "available_memory_bytes", lambda: 8 * 1024**3)
    res_def = CliRunner().invoke(app, ["doctor"])
    assert res_def.exit_code == 1
    assert "missing" in res_def.stdout
    assert "FAIL" in res_def.stdout

    res_qt = CliRunner().invoke(app, ["doctor", "-q"])
    assert res_qt.exit_code == 1
    assert "FAIL doctor:" in res_qt.stdout
    assert "tools" in res_qt.stdout
    assert "missing" in res_qt.stdout

    res_qj = CliRunner().invoke(app, ["doctor", "-q", "--json"])
    assert res_qj.exit_code == 1
    qdoc = json.loads(res_qj.stdout)
    assert qdoc["passed"] is False
    assert all(c["status"] in {"fail", "warn"} for c in qdoc["checks"])

    res_pass = CliRunner().invoke(app, ["doctor", "--headroom", "--json"])
    assert res_pass.exit_code == 0
    assert json.loads(res_pass.stdout)["scope"] == "headroom"
    txt_pass = CliRunner().invoke(app, ["doctor", "--headroom"])
    assert txt_pass.exit_code == 0
    assert "PASS headroom:" in txt_pass.stdout

    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git",))
    monkeypatch.setattr(
        "fmind_dot.state.State",
        lambda **_kw: State(runner=ScriptedRunner({"git"}, run=lambda *_a: CommandResult("ok\n", "", 0))),
    )
    res_pass_qj = CliRunner().invoke(app, ["doctor", "-q", "--json"])
    assert res_pass_qj.exit_code == 0
    assert len(res_pass_qj.stdout.encode("utf-8")) < 150
    assert json.loads(res_pass_qj.stdout) == {
        "schema": "dot.diagnostics/v1",
        "scope": "workstation",
        "passed": True,
        "checks": [],
    }
    res_hr_qj = CliRunner().invoke(app, ["doctor", "--headroom", "-q", "--json"])
    assert res_hr_qj.exit_code == 0
    assert json.loads(res_hr_qj.stdout)["checks"] == []

    res_hr_q_pass = CliRunner().invoke(app, ["doctor", "--headroom", "-q"])
    assert res_hr_q_pass.exit_code == 0
    assert res_hr_q_pass.stdout.strip().startswith("PASS headroom:")
    assert "GiB free" not in res_hr_q_pass.stdout
    assert "GiB available" not in res_hr_q_pass.stdout

    monkeypatch.setattr(system_module, "available_memory_bytes", lambda: 0)
    res_hr_q_fail = CliRunner().invoke(app, ["doctor", "--headroom", "-q"])
    assert res_hr_q_fail.exit_code == 1
    assert "FAIL headroom: memory" in res_hr_q_fail.stdout
    assert "GiB free" not in res_hr_q_fail.stdout

    monkeypatch.setattr(shutil, "disk_usage", lambda _p: SimpleNamespace(free=1 * 1024**3))
    res_fail = CliRunner().invoke(app, ["doctor", "--headroom"])
    assert res_fail.exit_code == 1
    assert "FAIL headroom:" in res_fail.stdout
    bad = CliRunner().invoke(app, ["doctor", "--headroom", "--fix"])
    assert bad.exit_code == 2


def test_doctor_quiet_reports_warn_and_deep_tool_probes(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    _setup_healthy_agents(tmp_path)
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("agy", "broken"))

    def probe_run(cmd: list[str], *_a: object) -> CommandResult:
        if Path(cmd[0]).name == "agy":
            return CommandResult("1.5.24\n", "", 0)
        return CommandResult("", "boom detail\n", 2)

    st = make_state(ScriptedRunner({"agy", "broken"}, run=probe_run))
    fast = {item.name: item for item in system_module._tool_results(st, deep=False)}
    assert fast["agy"].status == "pass"
    assert fast["broken"].status == "pass"

    deep = {item.name: item for item in system_module._tool_results(st, deep=True)}
    assert deep["agy"].status == "pass"
    assert deep["broken"].status == "fail"
    assert "exit 2: boom detail" in deep["broken"].details

    # Warn-only doctor -q reports WARN instead of PASS.
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("agy",))
    monkeypatch.setattr(shutil, "disk_usage", lambda _p: SimpleNamespace(free=15 * 1024**3))
    monkeypatch.setattr(
        "fmind_dot.state.State",
        lambda **_kw: State(runner=ScriptedRunner({"agy"}, run=lambda *_a: CommandResult("1.5.24\n", "", 0))),
    )
    res_warn = CliRunner().invoke(app, ["doctor", "-q"])
    assert res_warn.exit_code == 0
    assert "WARN doctor:" in res_warn.stdout


def test_doctor_chezmoi_config_drift(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    source = tmp_path / "src"
    source.mkdir()
    (source / ".chezmoi.toml.tmpl").write_text("[data]\n", encoding="utf-8")
    cfg = tmp_path / ".config/chezmoi/chezmoi.toml"
    cfg.parent.mkdir(parents=True)
    cfg.write_text("[data]\n", encoding="utf-8")
    os.utime(cfg, (1_700_000_000, 1_700_000_000))

    git_ts = {"value": "1700000100\n"}

    def run_cmd(cmd: list[str], *_a: object) -> CommandResult:
        if cmd[:2] == ["chezmoi", "source-path"]:
            return CommandResult(str(source) + "\n", "", 0)
        if cmd[0] == "git":
            return CommandResult(git_ts["value"], "", 0)
        return CommandResult("", "", 1)

    st = make_state(ScriptedRunner({"chezmoi", "git"}, run=run_cmd))
    by_name = {r.name: r for r in system_module._install_results(st)}
    assert by_name["chezmoi-config"].status == "warn"
    assert by_name["chezmoi-config"].condition == "stale"
    assert "chezmoi init" in by_name["chezmoi-config"].details

    git_ts["value"] = "1699999900\n"
    by_name = {r.name: r for r in system_module._install_results(st)}
    assert by_name["chezmoi-config"].status == "pass"


def test_doctor_audits_and_repairs_gws_and_dot_secrets_stores(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    gws_dir = tmp_path / ".config/gws"
    gws_dir.mkdir(parents=True)
    gws_dir.chmod(0o755)
    gws_key = gws_dir / ".encryption_key"
    gws_key.write_text("k", encoding="utf-8")
    gws_key.chmod(0o644)
    gws_meta = gws_dir / "account_timezone"
    gws_meta.write_text("UTC\n", encoding="utf-8")
    gws_meta.chmod(0o644)
    gws_profile = tmp_path / ".config/gws-client"
    gws_profile.mkdir(parents=True)
    gws_profile.chmod(0o700)
    gws_creds = gws_profile / "credentials.enc"
    gws_creds.write_text("c", encoding="utf-8")
    gws_creds.chmod(0o600)

    dot_secrets = tmp_path / ".config/dot/secrets"
    dot_secrets.mkdir(parents=True)
    dot_secrets.chmod(0o755)
    api_key = dot_secrets / "API_KEY"
    api_key.write_text("secret\n", encoding="utf-8")
    api_key.chmod(0o644)

    sonar_dir = tmp_path / ".sonar/sonarqube-cli"
    sonar_dir.mkdir(parents=True)
    sonar_dir.chmod(0o755)
    sonar_tokens = sonar_dir / "tokens.json"
    sonar_tokens.write_text('{"tokens": {}}\n', encoding="utf-8")
    sonar_tokens.chmod(0o644)
    custom_sonar = tmp_path / "custom-sonar-tokens.json"
    custom_sonar.write_text('{"tokens": {}}\n', encoding="utf-8")
    custom_sonar.chmod(0o644)
    monkeypatch.setenv("SONARQUBE_CLI_KEYCHAIN_FILE", str(custom_sonar))

    custom_gws = tmp_path / "custom-gws"
    custom_gws.mkdir(mode=0o755)
    custom_gws.chmod(0o755)
    outside = tmp_path / "outside.json"
    outside.write_text("x", encoding="utf-8")
    outside.chmod(0o644)
    (custom_gws / "a_client_secret.json").symlink_to(outside)
    custom_creds = custom_gws / "z_credentials.enc"
    custom_creds.write_text("enc", encoding="utf-8")
    custom_creds.chmod(0o644)
    monkeypatch.setenv("GOOGLE_WORKSPACE_CLI_CONFIG_DIR", str(custom_gws))

    before = {r.name: r for r in system_module._secret_results(fix=False)}
    assert before["~/.config/gws"].status == "fail"
    assert before["~/.config/gws-client"].status == "pass"
    assert before["~/.config/dot/secrets"].status == "fail"
    assert before["~/.sonar/sonarqube-cli"].status == "fail"
    assert before["~/custom-sonar-tokens.json"].status == "fail"
    assert before["~/custom-gws"].status == "fail"

    repaired = {r.name: r for r in system_module._secret_results(fix=True)}
    assert repaired["~/.config/gws"].status == "pass"
    assert repaired["~/.config/dot/secrets"].status == "pass"
    assert repaired["~/.sonar/sonarqube-cli"].status == "pass"
    assert repaired["~/custom-sonar-tokens.json"].status == "pass"
    assert dot_secrets.stat().st_mode & 0o777 == 0o700
    assert api_key.stat().st_mode & 0o777 == 0o600
    assert sonar_dir.stat().st_mode & 0o777 == 0o700
    assert sonar_tokens.stat().st_mode & 0o777 == 0o600
    assert custom_sonar.stat().st_mode & 0o777 == 0o600
    # Even though a_client_secret.json is a symlink (so ~/custom-gws still fails), z_credentials.enc was repaired.
    assert repaired["~/custom-gws"].status == "fail"
    assert "a_client_secret.json: not a regular file" in repaired["~/custom-gws"].details
    assert custom_gws.stat().st_mode & 0o777 == 0o700
    assert custom_creds.stat().st_mode & 0o777 == 0o600
    assert outside.stat().st_mode & 0o777 == 0o644
    assert gws_dir.stat().st_mode & 0o777 == 0o700
    assert gws_key.stat().st_mode & 0o777 == 0o600

    unreadable_dir = tmp_path / ".config/gws-locked"
    unreadable_dir.mkdir(mode=0o000)
    unreadable_dir.chmod(0o000)
    try:
        locked_check = {r.name: r for r in system_module._secret_results(fix=False)}
        assert locked_check["~/.config/gws-locked"].status == "fail"
        assert locked_check["~/.config/gws-locked"].details == "unable to inspect directory"
    finally:
        unreadable_dir.chmod(0o700)
