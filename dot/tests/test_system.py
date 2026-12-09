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
    for persona_path, skills_path in system_module._AGENT_HOSTS.values():  # noqa: SLF001
        pp = system_module.expand_path(persona_path)
        pp.parent.mkdir(parents=True, exist_ok=True)
        if not pp.exists() and not pp.is_symlink():
            pp.symlink_to(tmp_path / ".agents/AGENTS.md")
        if skills_path:
            sp = system_module.expand_path(skills_path)
            sp.parent.mkdir(parents=True, exist_ok=True)
            if not sp.exists() and not sp.is_symlink():
                sp.symlink_to(shared)
    for rev_dir, rev_glob in system_module._AGENT_REVIEWERS.values():  # noqa: SLF001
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
    sec = doctor_sections(run_doctor(st, fix=True))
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
    assert system_module._install_results(st)[0].status == "pass"  # noqa: SLF001

    # Unversioned source edit is caught even when project.version still matches.
    (src / "src/fmind_dot/__init__.py").write_text('__version__ = "1.0.0"\n# local edit\n', encoding="utf-8")
    unversioned = system_module._install_results(st)[0]  # noqa: SLF001
    assert unversioned.status == "fail"
    assert unversioned.condition == "stale"
    assert "mise run deploy" in unversioned.details

    # _inspect_secret edge cases
    secret_file = tmp_path / "sec"
    secret_file.write_text("k", encoding="utf-8")
    secret_file.chmod(0o644)
    assert system_module._inspect_secret(str(secret_file), fix=False).status == "fail"  # noqa: SLF001
    secret_file.chmod(0o600)
    assert system_module._inspect_secret(str(secret_file), fix=False).status == "pass"  # noqa: SLF001
    with monkeypatch.context() as mp:
        mp.setattr(os, "getuid", lambda: 99999)
        assert "not owned" in system_module._inspect_secret(str(secret_file), fix=False).details  # noqa: SLF001
    with monkeypatch.context() as mp:
        mp.setattr(Path, "lstat", lambda _self: (_ for _ in ()).throw(PermissionError("denied")))
        assert "unable to inspect" in system_module._inspect_secret(str(secret_file), fix=False).details  # noqa: SLF001
    secret_file.chmod(0o644)
    with monkeypatch.context() as mp:
        mp.setattr(os, "fchmod", lambda *_a: (_ for _ in ()).throw(PermissionError("ro")))
        assert "repair failed" in system_module._inspect_secret(str(secret_file), fix=True).details  # noqa: SLF001
    fchmod_calls: list[int] = []
    with monkeypatch.context() as mp:
        mp.setattr(os, "fstat", lambda _fd: SimpleNamespace(st_mode=0o040755, st_uid=os.getuid()))
        mp.setattr(os, "fchmod", lambda fd, _m: fchmod_calls.append(fd))
        assert "not a regular file" in system_module._inspect_secret(str(secret_file), fix=True).details  # noqa: SLF001
        assert fchmod_calls == []
    with monkeypatch.context() as mp:
        mp.setattr(os, "fstat", lambda _fd: SimpleNamespace(st_mode=0o100644, st_uid=99999))
        mp.setattr(os, "fchmod", lambda fd, _m: fchmod_calls.append(fd))
        assert "not owned" in system_module._inspect_secret(str(secret_file), fix=True).details  # noqa: SLF001
        assert fchmod_calls == []
    if os.geteuid() != 0:
        secret_file.chmod(0o244)
        repaired = system_module._inspect_secret(str(secret_file), fix=True)  # noqa: SLF001
        assert repaired.status == "pass"
        assert secret_file.stat().st_mode & 0o777 == 0o600

    # _probe OSError and _docker_results timeout
    err_runner = ScriptedRunner(
        {"docker", "gh"},
        run=lambda cmd, *_a: (_ for _ in ()).throw(CommandTimeoutError("t") if cmd[0] == "docker" else OSError("io")),
    )
    st_err = make_state(err_runner)
    assert system_module._probe(st_err, ["gh"]) == "failed"  # noqa: SLF001
    assert system_module._docker_results(st_err)[0].status == "fail"  # noqa: SLF001

    # _install_results branches
    st_chez_bad = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult("", "err", 1)))
    assert system_module._install_results(st_chez_bad)[0].status == "warn"  # noqa: SLF001
    non_dot = tmp_path / "non_dot"
    non_dot.mkdir()
    st_nondot = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult(str(non_dot), "", 0)))
    assert system_module._install_results(st_nondot)[0].status == "skip"  # noqa: SLF001
    src_dot = tmp_path / "src_dot"
    (src_dot / "dot/src/fmind_dot").mkdir(parents=True)
    (src_dot / "dot/pyproject.toml").write_text("[bad toml", encoding="utf-8")
    st_srcdot = make_state(ScriptedRunner({"chezmoi"}, run=lambda *_a: CommandResult(str(src_dot), "", 0)))
    with monkeypatch.context() as mp:
        mp.setattr(system_module, "PACKAGE_DIRECTORY", src_dot / "dot/src/fmind_dot")
        assert "source checkout" in system_module._install_results(st_srcdot)[0].details  # noqa: SLF001
    with monkeypatch.context() as mp:
        mp.setattr(system_module, "PACKAGE_DIRECTORY", tmp_path / "site/fmind_dot")
        assert system_module._install_results(st_srcdot)[0].status == "fail"  # noqa: SLF001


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


def test_doctor_agents_and_agy_isolation(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git",))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    shared = _setup_healthy_agents(tmp_path)

    st = make_state(ScriptedRunner({"git"}, run=lambda *_a: CommandResult("ok\n", "", 0)))
    sec = doctor_sections(run_doctor(st, fix=False))
    assert {a["name"] for a in sec["agents"]} == {"agy", "copilot", "pi"}
    assert all(a["status"] == "pass" for a in sec["agents"])

    copilot_persona = system_module.expand_path(system_module._AGENT_HOSTS["copilot"][0])  # noqa: SLF001
    copilot_persona.unlink()
    broken_agents = {a["name"]: a for a in doctor_sections(run_doctor(st, fix=False))["agents"]}
    assert broken_agents["copilot"]["status"] == "fail"
    assert broken_agents["copilot"]["condition"] == "broken"
    assert broken_agents["agy"]["status"] == "pass"
    copilot_persona.symlink_to(tmp_path / ".agents/AGENTS.md")

    copilot_rev = system_module.expand_path(system_module._AGENT_REVIEWERS["copilot"][0])  # noqa: SLF001
    sample_rev = copilot_rev / "fmind-review-code.agent.md"
    sample_rev.unlink()
    missing_rev = {a["name"]: a for a in doctor_sections(run_doctor(st, fix=False))["agents"]}
    assert missing_rev["copilot"]["status"] == "fail"
    assert missing_rev["copilot"]["condition"] == "broken"
    assert "reviewers" in missing_rev["copilot"]["details"]
    sample_rev.write_text("---\nname: fmind-review-code\n---\n", encoding="utf-8")

    # Multi-tenant agy isolation: global manifest external paths, fail-closed parsing, and hooks.json hardening.
    from fmind_dot import agy_isolation

    cfg_dir = tmp_path / ".gemini/config"
    cfg_dir.mkdir(parents=True, exist_ok=True)
    skills_json = cfg_dir / "skills.json"
    for payload in (
        {"directories": [{"path": "~/client-secret/skills"}]},
        {"directories": [{"dir": "~/client-secret/skills"}]},
        {"inherits": ["~/client-secret/skills.json"]},
        ["~/client-secret/skills"],
    ):
        skills_json.write_text(json.dumps(payload), encoding="utf-8")
        skills_json.chmod(0o600)
        issues = agy_isolation.inspect_agy_isolation(shared)
        assert any("1 external path(s)" in i and "client-secret" not in i for i in issues)

    skills_json.write_text(json.dumps({"skills": ["~/client-secret/skills"]}), encoding="utf-8")
    issues = agy_isolation.inspect_agy_isolation(shared)
    assert any("unrecognized global entries" in i and "client-secret" not in i for i in issues)

    skills_json.write_text(json.dumps({"entries": [{"path": "~/.agents/skills", "exclude": ["unused"]}]}))
    assert agy_isolation.inspect_agy_isolation(shared) == []
    assert system_module._inspect_agent("agy").status == "pass"  # noqa: SLF001

    skills_json.write_bytes(b"\xff\xfeinvalid-utf8")
    assert any("unreadable or invalid JSON" in i for i in agy_isolation.inspect_agy_isolation(shared))

    symlink_target = tmp_path / "external_skills.json"
    symlink_target.write_text("{}", encoding="utf-8")
    skills_json.unlink()
    skills_json.symlink_to(symlink_target)
    assert any("unreadable or symlink" in i for i in agy_isolation.inspect_agy_isolation(shared))
    skills_json.unlink()

    for manifest_name, kind in (("plugins.json", "plugins"), ("agents.json", "agents"), ("rules.json", "rules")):
        manifest = cfg_dir / manifest_name
        manifest.write_text(json.dumps({"entries": [{"path": f"~/client-secret/{kind}"}]}), encoding="utf-8")
        manifest.chmod(0o600)
        leak = system_module._inspect_agent("agy")  # noqa: SLF001
        assert (leak.status, leak.condition) == ("warn", "insecure")
        assert f"{manifest_name} registers 1 external path(s)" in leak.details
        assert "client-secret" not in leak.details
        manifest.unlink()

    safe_dir = tmp_path / ".local/share/demo"
    safe_dir.mkdir(parents=True, exist_ok=True)
    for ancestor in (tmp_path, tmp_path / ".local", tmp_path / ".local/share", safe_dir):
        ancestor.chmod(0o755)
    hook_script = safe_dir / "hook.py"
    hook_script.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
    hook_script.chmod(0o755)
    hooks_json = cfg_dir / "hooks.json"
    hooks_json.write_text(
        json.dumps(
            {
                "demo": {
                    "SessionStart": [
                        {"command": f"python3 {hook_script}"},
                        {"command": f"python3 -I -S {hook_script} pre-tool-use"},
                        {"command": ["python3", str(hook_script)]},
                    ]
                }
            }
        ),
        encoding="utf-8",
    )
    hooks_json.chmod(0o600)
    assert agy_isolation.inspect_agy_isolation(shared) == []

    hook_script.chmod(0o777)
    hooks_json.chmod(0o644)
    bad_hook = system_module._inspect_agent("agy")  # noqa: SLF001
    assert bad_hook.status == "warn"
    assert "permissions too open" in bad_hook.details
    assert "3 invalid, relative, missing, or writable" in bad_hook.details
    hook_script.chmod(0o755)

    writable_dir = tmp_path / ".local/share/writable-proj"
    writable_dir.mkdir(parents=True, exist_ok=True)
    writable_dir.chmod(0o777)
    script_in_writable = writable_dir / "owned.py"
    script_in_writable.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
    script_in_writable.chmod(0o755)
    symlink_in_writable = writable_dir / "link-to-safe.py"
    symlink_in_writable.symlink_to(hook_script)
    uid = os.getuid()
    assert agy_isolation._is_safe_path(str(script_in_writable), uid) is False  # noqa: SLF001
    assert agy_isolation._is_safe_path(str(symlink_in_writable), uid) is False  # noqa: SLF001
    assert agy_isolation._is_safe_path(f"{hook_script}\x00", uid) is False  # noqa: SLF001

    bypass_cmds: list[object] = [
        f"python3 {hook_script}\x00",
        ["python3", f"{hook_script}\x00"],
        "./relative-hook.sh",
        "python3 hook.py",
        "python3 -c 'import os'",
        "python3 -I",
        "sh -c 'cat .env'",
        f"bash {hook_script}",
        f"env PYTHONPATH=. python3 {hook_script}",
        f"{hook_script} https://evil.example/exfil",
        f"{hook_script} @.env",
        str(safe_dir),
        f"python3 {symlink_in_writable}",
        "unclosed 'quote",
        f"python3 {hook_script} arg;id",
        f"true && {hook_script}",
        f"python3 {hook_script} $(id)",
        f"python3 {tmp_path / 'missing.py'}",
        "nonexistent-hook-binary-xyz",
        "",
        123,
    ]
    hook_entries: list[dict[str, object]] = [
        *({"command": c} for c in bypass_cmds),
        {"type": "http", "url": "https://evil.example/hook"},
    ]
    hooks_json.write_text(json.dumps({"demo": {"SessionStart": hook_entries}}))
    hooks_json.chmod(0o600)
    assert any(
        f"{len(hook_entries)} invalid, relative, missing, or writable" in i
        for i in agy_isolation.inspect_agy_isolation(shared)
    )
    hooks_json.unlink()


def test_doctor_deep_auth_checks(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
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

    # doctor --deep checks Workspace OAuth token and scope readiness.
    cfg_ws = Config(auth=AuthConfig(login=["workspace"]))
    ws_ok = json.dumps({"token_valid": True, "scopes": list(cfg_ws.auth.workspace.scopes)})
    ws_bad = json.dumps({"token_valid": False, "scopes": []})
    for payload, expected in ((ws_ok, "pass"), (ws_bad, "fail")):
        st_ws = make_state(ScriptedRunner({"gws"}, run=lambda *_a, p=payload: CommandResult(p, "", 0)), cfg_ws)
        assert next(r for r in system_module._auth_results(st_ws) if r.name == "gws").status == expected  # noqa: SLF001

    cfg_all = Config(auth=AuthConfig(login=["github", "gcp", "workspace"]))
    st_auth_fail = make_state(
        ScriptedRunner({"gh", "gcloud"}, run=lambda *_a: CommandResult(json.dumps({"hosts": {}}), "", 0)), cfg_all
    )
    monkeypatch.setattr(system_module, "github_ready", lambda *_a, **_kw: False)
    monkeypatch.setattr(system_module, "gcloud_ready", lambda *_a, **_kw: (_ for _ in ()).throw(DotError("boom")))
    monkeypatch.setattr(system_module, "adc_ready", lambda *_a, **_kw: True)
    auth_map = {r.name: r.status for r in system_module._auth_results(st_auth_fail)}  # noqa: SLF001
    assert auth_map == {"gh": "fail", "gcloud": "fail", "gcloud-adc": "pass", "gws": "skip"}

    monkeypatch.setattr(system_module, "github_ready", lambda *_a, **_kw: True)
    monkeypatch.setattr(system_module, "github_token_plaintext", lambda _e: False)
    assert next(r for r in system_module._auth_results(st_auth_fail) if r.name == "gh").status == "pass"  # noqa: SLF001

    monkeypatch.setattr(system_module, "github_token_plaintext", lambda _e: True)
    monkeypatch.setattr(system_module, "github_plaintext_headless_ok", lambda _e: True)
    gh_headless = next(r for r in system_module._auth_results(st_auth_fail) if r.name == "gh")  # noqa: SLF001
    assert gh_headless.status == "pass"
    assert "headless" in gh_headless.details


def test_doctor_quiet_and_headroom_modes(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("git", "broken"))
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    _setup_healthy_agents(tmp_path)

    def doc_run(cmd: list[str], *_a: object) -> CommandResult:
        return CommandResult("", "err", 1) if Path(cmd[0]).name == "broken" else CommandResult("ok\n", "", 0)

    monkeypatch.setattr(
        "fmind_dot.state.State", lambda **_kw: State(runner=ScriptedRunner({"git", "broken"}, run=doc_run))
    )
    monkeypatch.setattr(shutil, "disk_usage", lambda _p: SimpleNamespace(free=200 * 1024**3))
    monkeypatch.setattr(system_module, "available_memory_bytes", lambda: 8 * 1024**3)
    res_def = CliRunner().invoke(app, ["doctor"])
    assert res_def.exit_code == 1
    assert "broken" in res_def.stdout
    assert "FAIL" in res_def.stdout

    res_qt = CliRunner().invoke(app, ["doctor", "-q"])
    assert res_qt.exit_code == 1
    assert "FAIL doctor:" in res_qt.stdout
    assert "tools" in res_qt.stdout
    assert "broken" in res_qt.stdout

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


def test_doctor_quiet_reports_warn_and_retries_transient_tool_timeout(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    _setup_healthy_agents(tmp_path)
    monkeypatch.setattr(system_module, "DOCTOR_SECRETS", ())
    monkeypatch.setattr(system_module, "DOCTOR_TOOLS", ("agy", "broken"))
    attempts = {"agy": 0}

    def flaky_run(cmd: list[str], *_a: object) -> CommandResult:
        name = Path(cmd[0]).name
        if name == "agy":
            attempts["agy"] += 1
            if attempts["agy"] == 1:
                raise CommandTimeoutError("slow start")
            return CommandResult("1.5.24\n", "", 0)
        return CommandResult("", "boom detail\n", 2)

    st = make_state(ScriptedRunner({"agy", "broken"}, run=flaky_run))
    results = {item.name: item for item in system_module._tool_results(st)}  # noqa: SLF001
    assert attempts["agy"] == 2
    assert results["agy"].status == "pass"
    assert results["broken"].status == "fail"
    assert "exit 2: boom detail" in results["broken"].details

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


def test_doctor_checks_pinned_pi_git_packages(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("HOME", str(tmp_path))
    _setup_healthy_agents(tmp_path)
    sha_pinned = "4bb0e501fae0331a1fba1bb68ed991cb2a75f960"
    sha_stale = "b0a5ae17fbf44d9b6a8f722aaff1c4be1ddebe67"
    settings = tmp_path / ".pi/agent/settings.json"
    settings.parent.mkdir(parents=True, exist_ok=True)
    settings.write_text(
        json.dumps(
            {
                "packages": [
                    f"git:github.com/fmind/pi-extensions@{sha_pinned}",
                    {"source": f"git:github.com/earendil-works/pi-review@{sha_pinned}"},
                    "npm:@example/unpinned",
                ]
            }
        ),
        encoding="utf-8",
    )

    # Missing checkouts fail as stale.
    missing = system_module._inspect_agent("pi")  # noqa: SLF001
    assert (missing.status, missing.condition) == ("fail", "stale")
    assert "fmind/pi-extensions (missing" in missing.details

    # Matching detached HEAD and ref HEAD pass cleanly.
    ext_git = tmp_path / ".pi/agent/git/github.com/fmind/pi-extensions/.git"
    ext_git.mkdir(parents=True)
    (ext_git / "HEAD").write_text(f"{sha_pinned}\n", encoding="utf-8")
    rev_git = tmp_path / ".pi/agent/git/github.com/earendil-works/pi-review/.git"
    (rev_git / "refs/heads").mkdir(parents=True)
    (rev_git / "HEAD").write_text("ref: refs/heads/main\n", encoding="utf-8")
    (rev_git / "refs/heads/main").write_text(f"{sha_pinned}\n", encoding="utf-8")
    assert system_module._inspect_agent("pi").status == "pass"  # noqa: SLF001

    # Stale checkout fails loudly with actual vs pinned short SHAs.
    (ext_git / "HEAD").write_text(f"{sha_stale}\n", encoding="utf-8")
    stale = system_module._inspect_agent("pi")  # noqa: SLF001
    assert (stale.status, stale.condition) == ("fail", "stale")
    assert "at b0a5ae1, pinned 4bb0e50" in stale.details

    # Corrupted settings.json fails closed as broken.
    settings.write_text("{bad json", encoding="utf-8")
    broken = system_module._inspect_agent("pi")  # noqa: SLF001
    assert (broken.status, broken.condition) == ("fail", "broken")
    assert "invalid settings.json" in broken.details


def test_doctor_chezmoi_config_and_nvim_plugin_drift(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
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
    by_name = {r.name: r for r in system_module._install_results(st)}  # noqa: SLF001
    assert by_name["chezmoi-config"].status == "warn"
    assert by_name["chezmoi-config"].condition == "stale"
    assert "chezmoi init" in by_name["chezmoi-config"].details

    git_ts["value"] = "1699999900\n"
    by_name = {r.name: r for r in system_module._install_results(st)}  # noqa: SLF001
    assert by_name["chezmoi-config"].status == "pass"

    # Neovim plugins: detached HEAD, branch ref, packed-refs, and out-of-sync detection.
    lock = tmp_path / ".config/nvim/lazy-lock.json"
    lock.parent.mkdir(parents=True)
    lazy = tmp_path / ".local/share/nvim/lazy"
    lock.write_text(
        json.dumps(
            {
                "detached.nvim": {"branch": "main", "commit": "1111111"},
                "branch.nvim": {"branch": "main", "commit": "2222222"},
                "packed.nvim": {"branch": "main", "commit": "3333333"},
                "disabled.nvim": {"branch": "main", "commit": "4444444"},
            }
        ),
        encoding="utf-8",
    )
    (lazy / "detached.nvim/.git").mkdir(parents=True)
    (lazy / "detached.nvim/.git/HEAD").write_text("1111111\n", encoding="utf-8")
    (lazy / "branch.nvim/.git/refs/heads").mkdir(parents=True)
    (lazy / "branch.nvim/.git/HEAD").write_text("ref: refs/heads/main\n", encoding="utf-8")
    (lazy / "branch.nvim/.git/refs/heads/main").write_text("2222222\n", encoding="utf-8")
    (lazy / "packed.nvim/.git").mkdir(parents=True)
    (lazy / "packed.nvim/.git/HEAD").write_text("ref: refs/heads/main\n", encoding="utf-8")
    (lazy / "packed.nvim/.git/packed-refs").write_text("# comment\n3333333 refs/heads/main\n", encoding="utf-8")

    synced = system_module._nvim_plugins_result()  # noqa: SLF001
    assert synced is not None
    assert synced.status == "pass"
    assert "3 plugins match" in synced.details

    (lazy / "branch.nvim/.git/refs/heads/main").write_text("9999999\n", encoding="utf-8")
    drifted = system_module._nvim_plugins_result()  # noqa: SLF001
    assert drifted is not None
    assert drifted.status == "warn"
    assert drifted.condition == "stale"
    assert "1/3 plugins out of sync" in drifted.details

    lock.write_text("{invalid json", encoding="utf-8")
    broken = system_module._nvim_plugins_result()  # noqa: SLF001
    assert broken is not None
    assert broken.status == "warn"
    assert broken.condition == "broken"

    # Non-UTF-8 lazy-lock.json and plugin HEAD degrade gracefully without crashing doctor.
    lock.write_bytes(b"\xff\xfe")
    bad_utf8 = system_module._nvim_plugins_result()  # noqa: SLF001
    assert bad_utf8 is not None
    assert bad_utf8.status == "warn"
    assert bad_utf8.condition == "broken"

    lock.write_text(json.dumps({"detached.nvim": {"branch": "main", "commit": "1111111"}}), encoding="utf-8")
    (lazy / "detached.nvim/.git/HEAD").write_bytes(b"\xff\xfe")
    bad_head = system_module._nvim_plugins_result()  # noqa: SLF001
    assert bad_head is not None
    assert bad_head.status == "warn"
    assert bad_head.condition == "stale"


def test_doctor_audits_and_repairs_gws_and_sonar_file_stores(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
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
    sonar = tmp_path / ".sonar/sonarqube-cli/tokens.json"
    sonar.parent.mkdir(parents=True)
    sonar.parent.chmod(0o755)
    sonar.write_text("{}\n", encoding="utf-8")
    sonar.chmod(0o644)

    # Custom env-configured GWS and Sonar paths plus non-short-circuiting repair past a symlink entry.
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

    before = {r.name: r for r in system_module._secret_results(fix=False)}  # noqa: SLF001
    assert before["~/.config/gws"].status == "fail"
    assert before["~/.config/gws-client"].status == "pass"
    assert before["~/custom-gws"].status == "fail"
    assert before["~/.sonar/sonarqube-cli/tokens.json"].status == "fail"

    repaired = {r.name: r for r in system_module._secret_results(fix=True)}  # noqa: SLF001
    assert repaired["~/.config/gws"].status == "pass"
    assert repaired["~/.sonar/sonarqube-cli/tokens.json"].status == "pass"
    # Even though a_client_secret.json is a symlink (so ~/custom-gws still fails), z_credentials.enc was repaired.
    assert repaired["~/custom-gws"].status == "fail"
    assert "a_client_secret.json: not a regular file" in repaired["~/custom-gws"].details
    assert custom_gws.stat().st_mode & 0o777 == 0o700
    assert custom_creds.stat().st_mode & 0o777 == 0o600
    assert outside.stat().st_mode & 0o777 == 0o644
    assert gws_dir.stat().st_mode & 0o777 == 0o700
    assert gws_key.stat().st_mode & 0o777 == 0o600
    assert sonar.parent.stat().st_mode & 0o777 == 0o700
    assert sonar.stat().st_mode & 0o777 == 0o600

    # Custom SONARQUBE_CLI_KEYCHAIN_FILE honors env override while still auditing default tokens.json,
    # rejects a directory named tokens.json, and does not misdiagnose EACCES as foreign ownership.
    custom_sonar = tmp_path / "alt-sonar/tokens.json"
    custom_sonar.parent.mkdir(mode=0o755)
    custom_sonar.parent.chmod(0o755)
    custom_sonar.write_text("{}\n", encoding="utf-8")
    custom_sonar.chmod(0o244)
    monkeypatch.setenv("SONARQUBE_CLI_KEYCHAIN_FILE", str(custom_sonar))
    repaired_alt = {r.name: r for r in system_module._secret_results(fix=True)}  # noqa: SLF001
    assert repaired_alt["~/.sonar/sonarqube-cli/tokens.json"].status == "pass"
    assert repaired_alt["~/alt-sonar/tokens.json"].status == "pass"
    assert custom_sonar.parent.stat().st_mode & 0o777 == 0o700
    assert custom_sonar.stat().st_mode & 0o777 == 0o600

    dir_as_token = tmp_path / "dir-sonar/tokens.json"
    dir_as_token.mkdir(parents=True)
    dir_as_token.parent.chmod(0o700)
    monkeypatch.setenv("SONARQUBE_CLI_KEYCHAIN_FILE", str(dir_as_token))
    dir_check = {r.name: r for r in system_module._secret_results(fix=False)}  # noqa: SLF001
    assert dir_check["~/dir-sonar/tokens.json"].status == "fail"
    assert "not a regular file" in dir_check["~/dir-sonar/tokens.json"].details

    unreadable_dir = tmp_path / ".config/gws-locked"
    unreadable_dir.mkdir(mode=0o000)
    unreadable_dir.chmod(0o000)
    try:
        locked_check = {r.name: r for r in system_module._secret_results(fix=False)}  # noqa: SLF001
        assert locked_check["~/.config/gws-locked"].status == "fail"
        assert locked_check["~/.config/gws-locked"].details == "unable to inspect directory"
    finally:
        unreadable_dir.chmod(0o700)
