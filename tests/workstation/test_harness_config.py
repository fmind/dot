"""Exercise chezmoi config templates, JSON/JSONC merges, Zellij config, trust hook, and Antigravity guard."""

from __future__ import annotations

import json
import os
import shlex
import shutil
import subprocess
import tomllib
from dataclasses import dataclass
from pathlib import Path

import pytest

from repo_helpers import ROOT, chezmoi, native_binary


@dataclass
class HarnessEnv:
    home: Path
    source: Path
    config: Path

    def render(self, template: str, content: str, overrides: dict[str, str] | None = None) -> str:
        env = dict(os.environ, HOME=str(self.home))
        env.update(overrides or {})
        template_path = self.home / "input.tmpl"
        template_path.write_text((ROOT / template).read_text())
        return chezmoi(
            self.source,
            "execute-template",
            "--with-stdin",
            "--file",
            str(template_path),
            config=self.config,
            stdin=content,
            env=env,
        )


@pytest.fixture
def harness(tmp_path: Path) -> HarnessEnv:
    source = tmp_path / "source"
    source.mkdir()
    config = tmp_path / "chezmoi.toml"
    config.write_text("")
    return HarnessEnv(tmp_path, source, config)


def test_git_identity_and_personal_override_precedence(harness: HarnessEnv) -> None:
    name = 'Ada "Lovelace" # tools \\ engineering'
    harness.config.write_text(f'[data]\ngit_name = {json.dumps(name)}\ngit_email = "ada@example.com"\n')
    rendered = harness.home / "gitconfig"
    rendered.write_text(harness.render("dot_gitconfig.tmpl", ""))
    for key, expected in (("user.name", name), ("user.email", "ada@example.com")):
        res = subprocess.run(
            ["git", "config", "--file", str(rendered), "--get", key],
            capture_output=True,
            text=True,
            timeout=10,
            check=True,
        )
        assert res.stdout.rstrip("\n") == expected

    # Personal email defaults before chezmoi init adds prompt; git_personal_name overrides when set.
    harness.config.write_text('[data]\ngit_email = "ada@work.example"\n')
    default_personal = harness.render("dot_config/git/personal.gitconfig.tmpl", "")
    assert 'email = "github@fmind.dev"' in default_personal
    assert "name =" not in default_personal
    assert "gpgSign = false" in default_personal
    harness.config.write_text('[data]\ngit_email = "ada@work.example"\ngit_personal_name = "Ada (Personal)"\n')
    assert 'name = "Ada (Personal)"' in harness.render("dot_config/git/personal.gitconfig.tmpl", "")

    # Machine-local work overrides apply to work checkouts without bleeding into personal checkouts.
    harness.config.write_text(
        '[data]\ngit_name = "Ada"\ngit_email = "ada@work.example"\ngit_personal_email = "ada@personal.example"\n'
    )
    (harness.home / ".config/git").mkdir(parents=True)
    (harness.home / ".ssh").mkdir(parents=True)
    signing_key = harness.home / ".ssh/id_ed25519_signing"
    signing_key.write_text("fixture\n")
    (harness.home / ".config/git/personal.gitconfig").write_text(
        harness.render("dot_config/git/personal.gitconfig.tmpl", "")
    )
    corp_key, corp_signers = str(harness.home / "corp_key"), str(harness.home / "corp_signers")
    (harness.home / ".config/git/config.local").write_text(
        f'[user]\n\temail = "ada@local-work.example"\n\tname = "Ada (Corp)"\n\tsigningKey = "{corp_key}"\n'
        f'[gpg]\n\tformat = openpgp\n[gpg "ssh"]\n\tallowedSignersFile = "{corp_signers}"\n'
    )
    rendered.write_text(harness.render("dot_gitconfig.tmpl", ""))
    env = {**os.environ, "HOME": str(harness.home), "GIT_CONFIG_GLOBAL": str(rendered), "GIT_CONFIG_NOSYSTEM": "1"}
    personal_signers = str(harness.home / ".config/git/allowed_signers")
    for directory, exp_email, exp_name, exp_key, exp_signers in (
        ("fmind/project", "ada@personal.example", "Ada", str(signing_key), personal_signers),
        ("source", "ada@personal.example", "Ada", str(signing_key), personal_signers),
        ("work/project", "ada@local-work.example", "Ada (Corp)", corp_key, corp_signers),
    ):
        repo = harness.home / directory
        repo.mkdir(parents=True, exist_ok=True)
        subprocess.run(["git", "init", "-q", str(repo)], env=env, timeout=10, check=True)
        for key, expected, is_path in (
            ("user.email", exp_email, False),
            ("user.name", exp_name, False),
            ("user.signingkey", exp_key, True),
            ("gpg.ssh.allowedSignersFile", exp_signers, True),
        ):
            cmd = ["git", "-C", str(repo), "config", *(["--type=path"] if is_path else []), key]
            out = subprocess.run(cmd, capture_output=True, text=True, env=env, timeout=10, check=True).stdout
            assert out.strip() == expected


def test_chezmoi_toml_preserves_host_local_data_overrides(harness: HarnessEnv) -> None:
    shutil.copyfile(ROOT / ".chezmoi.toml.tmpl", harness.source / ".chezmoi.toml.tmpl")
    harness.config.write_text(
        '[data]\ngit_name = "Ada"\ngit_email = "ada@work.example"\n'
        'git_personal_email = "ada@personal.example"\ngit_personal_name = "Ada (Personal)"\n'
    )
    env = {"HOME": str(harness.home), "PATH": os.environ.get("PATH", os.defpath)}
    chezmoi(
        harness.source,
        "init",
        "--promptDefaults",
        "--config-path",
        str(harness.config),
        "--persistent-state",
        str(harness.home / "state.boltdb"),
        config=harness.config,
        env=env,
    )
    assert tomllib.loads(harness.config.read_text(encoding="utf-8"))["data"]["git_personal_name"] == "Ada (Personal)"


def _merge_repo_spec(
    spec_name: str,
    content: str,
    home: Path,
    *,
    env: dict[str, str] | None = None,
    os_name: str = "linux",
) -> str:
    from fmind_dot.sync import merge_spec

    rendered, status = merge_spec(
        ROOT / "configs" / spec_name,
        content,
        home=home,
        env=env or {},
        os_name=os_name,
    )
    if status == "skipped-missing":
        return ""
    return content if rendered is None else rendered


def test_copilot_and_lsp_configs_preserve_preferences_and_enforce_policy(harness: HarnessEnv) -> None:
    original = {
        "model": "account-model",
        "effortLevel": "medium",
        "customAgents": {"defaultLocalOnly": False, "extra": "kept"},
        "ide": {"autoConnect": True, "openDiffOnEdit": False},
        "memory": True,
        "autoUpdate": True,
        "includeCoAuthoredBy": True,
        "trusted_folders": [],
        "customOption": False,
    }
    rendered = _merge_repo_spec("copilot-settings.json", json.dumps(original), harness.home)
    data = json.loads(rendered)
    assert data["model"] == "account-model"
    assert data["effortLevel"] == "medium"
    assert data["trusted_folders"] == []
    assert data["customOption"] is False
    assert data["customAgents"] == {"defaultLocalOnly": True, "extra": "kept"}
    assert data["ide"] == {"autoConnect": False, "openDiffOnEdit": False}
    assert data["memory"] is False
    assert data["autoUpdate"] is False
    assert data["includeCoAuthoredBy"] is False
    assert data["editorMode"] == "vim"
    assert _merge_repo_spec("copilot-settings.json", rendered, harness.home) == rendered
    fresh = json.loads(_merge_repo_spec("copilot-settings.json", "", harness.home))
    assert fresh["model"] == "auto"
    assert fresh["defaultMode"] == "autopilot"
    assert fresh["enabledPlugins"] == {"computer-use": False}
    assert fresh["customAgents"] == {"defaultLocalOnly": True}

    lsp_data = json.loads((ROOT / "private_dot_copilot/lsp-config.json").read_text(encoding="utf-8"))["lspServers"]
    assert lsp_data["ty"]["command"] == "ty"
    assert lsp_data["ty"]["args"] == ["server"]
    assert lsp_data["ty"]["fileExtensions"][".py"] == "python"


def test_pi_and_pi_voice_merges(harness: HarnessEnv) -> None:
    original = {
        "defaultProvider": "google-vertex",
        "defaultModel": "gemini-4-neon",
        "compaction": {"reserveTokens": 4096, "keepRecentTokens": 8000},
        "enableAnalytics": True,
        "defaultProjectTrust": "always",
        "notices": {"cacheMisses": False, "customNotice": True},
        "customOption": "kept",
    }
    rendered = _merge_repo_spec("pi-settings.json", json.dumps(original), harness.home)
    data = json.loads(rendered)
    assert data["defaultProvider"] == "google-vertex"
    assert data["customOption"] == "kept"
    assert data["enableAnalytics"] is False
    assert data["defaultProjectTrust"] == "ask"
    assert data["notices"]["cacheMisses"] is True
    assert data["notices"]["customNotice"] is True
    assert data["theme"] == "fmind"
    assert all(pkg.startswith("git:github.com/") and len(pkg.rsplit("@", 1)[1]) == 40 for pkg in data["packages"])
    assert _merge_repo_spec("pi-settings.json", rendered, harness.home) == rendered
    fresh = json.loads(_merge_repo_spec("pi-settings.json", "", harness.home))
    assert fresh["enableAnalytics"] is False
    assert fresh["defaultTools"] == ["+codemode", "+grep", "+find", "+ls"]

    assert _merge_repo_spec("pi-voice.json", "", harness.home) == ""
    v_rendered = _merge_repo_spec(
        "pi-voice.json",
        json.dumps({"version": 1, "shortcut": "ctrl+space", "transcribeFileExposure": "direct"}),
        harness.home,
    )
    assert json.loads(v_rendered)["transcribeFileExposure"] == "deferred"
    assert _merge_repo_spec("pi-voice.json", v_rendered, harness.home) == v_rendered


def test_antigravity_settings_cloud_override_and_remote_config_merges(harness: HarnessEnv) -> None:
    original = {
        "model": "account-model",
        "allowNonWorkspaceAccess": False,
        "gcp": {"project": "host-project", "location": "host-location", "extra": "preserved"},
        "permissions": {"allow": ["command(git)"], "deny": ["command(rm -rf)"]},
        "trustedWorkspaces": [],
        "verbosity": "low",
        "showFeedbackSurvey": True,
        "showTips": True,
        "accountOption": False,
    }
    rendered = _merge_repo_spec("antigravity-settings.json", json.dumps(original), harness.home)
    data = json.loads(rendered)
    for k, v in original.items():
        if k not in {"showFeedbackSurvey", "showTips"}:
            assert data[k] == v
    assert data["showFeedbackSurvey"] is False
    assert data["showTips"] is False
    assert data["editorMode"] == "vim"
    display = str(harness.home / ".gemini/antigravity-cli/display.py")
    expected_python = "/usr/bin/python3" if Path("/usr/bin/python3").exists() else "python3"
    for field, mode in (("statusLine", "statusline"), ("title", "title")):
        assert data[field]["enabled"] is True
        assert shlex.split(data[field]["command"]) == ["exec", expected_python, "-I", "-S", display, mode]
    assert _merge_repo_spec("antigravity-settings.json", rendered, harness.home) == rendered
    fresh = json.loads(_merge_repo_spec("antigravity-settings.json", "", harness.home))
    assert fresh["verbosity"] == "medium"
    assert "permissions" not in fresh
    assert "trustedWorkspaces" not in fresh

    # Explicit cloud overrides are JSON-safe and require ANTIGRAVITY_CLOUD_PROJECT.
    gcp_orig = json.dumps({"gcp": {"project": "host", "location": "region", "extra": True}})
    assert (
        json.loads(
            _merge_repo_spec(
                "antigravity-settings.json", gcp_orig, harness.home, env={"ANTIGRAVITY_CLOUD_LOCATION": "ignored"}
            )
        )["gcp"]["location"]
        == "region"
    )
    for extra_env, loc in (({}, "global"), ({"ANTIGRAVITY_CLOUD_LOCATION": "explicit-region"}, "explicit-region")):
        merged = json.loads(
            _merge_repo_spec(
                "antigravity-settings.json",
                gcp_orig,
                harness.home,
                env=extra_env | {"ANTIGRAVITY_CLOUD_PROJECT": 'project-"quote'},
            )
        )
        assert merged["gcp"] == {"project": 'project-"quote', "location": loc, "extra": True}

    # Remote config preserves host identity and merges managed permission grants.
    r_orig = {
        "userSettings": {
            "cliRemoteControlHostname": "fixture-host",
            "themeMode": "THEME_MODE_DARK",
            "allowAgentAccessNonWorkspaceFiles": False,
            "nonWorkspaceFileAccessPolicy": "AGENT_SETTING_POLICY_ASK",
            "globalPermissionGrants": {
                "allow": ["read_file(/fixture)", "read_file(/fixture)"],
                "ask": ["execute_url(example.com)"],
                "deny": ["command(rm *)"],
            },
            "autoExecutionPolicy": "CASCADE_COMMANDS_AUTO_EXECUTION_OFF",
        },
        "customState": {"keep": True},
    }
    r_rendered = _merge_repo_spec("antigravity-remote.json", json.dumps(r_orig), harness.home)
    r_data = json.loads(r_rendered)
    us = r_data["userSettings"]
    managed = ["read_file(*)", "write_file(*)", "command(*)", "read_url(*)", "execute_url(*)", "mcp(*)"]
    assert us["cliRemoteControlHostname"] == "fixture-host"
    assert us["allowAgentAccessNonWorkspaceFiles"] is False
    assert us["globalPermissionGrants"]["allow"] == ["read_file(/fixture)", *managed]
    assert us["globalPermissionGrants"]["deny"] == ["command(rm *)"]
    assert r_data["customState"] == {"keep": True}
    assert us["autoExecutionPolicy"] == "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"
    assert _merge_repo_spec("antigravity-remote.json", r_rendered, harness.home) == r_rendered
    r_fresh = json.loads(_merge_repo_spec("antigravity-remote.json", "", harness.home))["userSettings"]
    assert "cliRemoteControlHostname" not in r_fresh
    assert r_fresh["globalPermissionGrants"] == {"allow": managed}


def test_keybindings_docker_and_hooks_configs(harness: HarnessEnv, monkeypatch: pytest.MonkeyPatch) -> None:
    agy_kb = _merge_repo_spec(
        "antigravity-keybindings.json",
        json.dumps({"voice.start_dictation": ["f8"], "edit.open_editor": ["ctrl+g"]}),
        harness.home,
    )
    agy_kb_data = json.loads(agy_kb)
    assert agy_kb_data["voice.start_dictation"] == ["f8"]
    assert agy_kb_data["edit.open_editor"] == ["alt+e", "ctrl+g"]
    assert _merge_repo_spec("antigravity-keybindings.json", agy_kb, harness.home) == agy_kb

    pi_kb = json.loads((ROOT / "private_dot_pi/private_agent/private_keybindings.json").read_text(encoding="utf-8"))
    assert pi_kb["app.editor.external"] == ["alt+e", "ctrl+g"]

    d_orig = {"auths": {"https://index.docker.io/v1/": {}}, "currentContext": "colima"}
    d_rendered = _merge_repo_spec("docker-config.json", json.dumps(d_orig), harness.home, os_name="darwin")
    d_data = json.loads(d_rendered)
    assert d_data["auths"] == d_orig["auths"]
    assert d_data["currentContext"] == "colima"
    assert d_data["cliPluginsExtraDirs"] == [str(harness.home / ".local/share/mise/shims")]
    assert _merge_repo_spec("docker-config.json", d_rendered, harness.home, os_name="darwin") == d_rendered

    host_hooks = {"brain-framework": {"SessionStart": [{"command": "bf hook session-start", "timeout": 10}]}}
    h_rendered = _merge_repo_spec("antigravity-hooks.json", json.dumps(host_hooks), harness.home)
    h_data = json.loads(h_rendered)
    assert h_data["brain-framework"] == host_hooks["brain-framework"]
    assert "run_command" in h_data["fmind-dot-guard"]["PreToolUse"][0]["matcher"]
    assert "run_workflow" in h_data["fmind-dot-guard"]["PreToolUse"][0]["matcher"]
    assert "run_workflow" in h_data["fmind-dot-guard"]["PostToolUse"][0]["matcher"]
    assert "read_file" in h_data["fmind-dot-guard"]["PostToolUse"][0]["matcher"]
    assert _merge_repo_spec("antigravity-hooks.json", h_rendered, harness.home) == h_rendered

    c_rendered = _merge_repo_spec("copilot-hooks.json", "", harness.home)
    c_data = json.loads(c_rendered)
    assert c_data["version"] == 1
    c_hook = c_data["hooks"]["preToolUse"][0]
    assert c_hook["type"] == "command"
    assert c_hook["bash"].endswith("guard.py copilot")
    assert "bash" in c_hook["matcher"]
    assert "apply_patch" in c_hook["matcher"]
    assert _merge_repo_spec("copilot-hooks.json", c_rendered, harness.home) == c_rendered

    from fmind_dot.agy_isolation import inspect_agy_isolation

    for rel in (".gemini", ".gemini/antigravity-cli", ".gemini/config", ".agents/skills", "bin"):
        d = harness.home / rel
        d.mkdir(parents=True, exist_ok=True)
        d.chmod(0o700)
    bf_stub = harness.home / "bin/bf"
    bf_stub.write_text("#!/bin/sh\nexit 0\n", encoding="utf-8")
    bf_stub.chmod(0o755)
    guard_dst = harness.home / ".gemini/antigravity-cli/guard.py"
    shutil.copyfile(ROOT / "private_dot_gemini/private_antigravity-cli/guard.py", guard_dst)
    guard_dst.chmod(0o644)
    hooks_dst = harness.home / ".gemini/config/hooks.json"
    hooks_dst.write_text(h_rendered, encoding="utf-8")
    hooks_dst.chmod(0o600)
    monkeypatch.setenv("HOME", str(harness.home))
    monkeypatch.setenv("PATH", f"{harness.home / 'bin'}{os.pathsep}{os.environ.get('PATH', os.defpath)}")
    assert inspect_agy_isolation(harness.home / ".agents/skills") == []


def test_repo_config_specs_error_handling_and_precision(harness: HarnessEnv) -> None:
    from fmind_dot.errors import DotError

    specs = sorted(p.name for p in (ROOT / "configs").glob("*.json"))
    assert specs == [
        "antigravity-hooks.json",
        "antigravity-keybindings.json",
        "antigravity-remote.json",
        "antigravity-settings.json",
        "copilot-hooks.json",
        "copilot-settings.json",
        "docker-config.json",
        "pi-settings.json",
        "pi-voice.json",
    ]
    for content in ('{"unfinished":', "[]", "null", '"string"'):
        with pytest.raises(DotError):
            _merge_repo_spec("copilot-settings.json", content, harness.home)
    for spec in specs:
        os_name = "darwin" if spec == "docker-config.json" else "linux"
        with pytest.raises(DotError):
            _merge_repo_spec(spec, '{"unfinished":', harness.home, os_name=os_name)

    for payload, pattern in (
        ({"userSettings": []}, r"userSettings must be an object"),
        ({"userSettings": False}, r"userSettings must be an object"),
        ({"userSettings": {"globalPermissionGrants": 0}}, r"globalPermissionGrants must be an object"),
        (
            {"userSettings": {"globalPermissionGrants": {"allow": {}}}},
            r"globalPermissionGrants\.allow must be an array",
        ),
    ):
        with pytest.raises(DotError, match=pattern):
            _merge_repo_spec("antigravity-remote.json", json.dumps(payload), harness.home)
    for payload in ({"userSettings": None}, {"userSettings": {"globalPermissionGrants": {"allow": None}}}):
        assert (
            len(
                json.loads(_merge_repo_spec("antigravity-remote.json", json.dumps(payload), harness.home))[
                    "userSettings"
                ]["globalPermissionGrants"]["allow"]
            )
            == 6
        )

    # Converged bytes preserve formatting and 64-bit integer precision.
    converged = json.loads(_merge_repo_spec("antigravity-settings.json", "", harness.home))
    converged["hostCounter"] = 9007199254740993
    host = json.dumps(dict(reversed(converged.items())), indent=4)
    assert _merge_repo_spec("antigravity-settings.json", host, harness.home) == host
    drifted = json.loads(
        _merge_repo_spec(
            "antigravity-settings.json",
            json.dumps({"hostCounter": 9007199254740993, "editorMode": "x"}),
            harness.home,
        )
    )
    assert drifted["hostCounter"] == 9007199254740993
    assert drifted["editorMode"] == "vim"

    # Native JSONC preserves comments on Copilot settings and fails closed on strict JSON callers.
    original = '{/* host preference */ "hostCounter":9007199254740993,"hostUrl":"https://example.com/a//b",}'
    rendered = _merge_repo_spec("copilot-settings.json", original, harness.home)
    assert json.loads(rendered)["hostCounter"] == 9007199254740993
    commented = "// host notes\n" + rendered.rstrip()[:-1].rstrip() + ",\n}\n"
    assert _merge_repo_spec("copilot-settings.json", commented, harness.home) == commented
    with pytest.raises(DotError):
        _merge_repo_spec("copilot-settings.json", '{"incomplete": /* unfinished', harness.home)
    with pytest.raises(DotError):
        _merge_repo_spec("antigravity-settings.json", original, harness.home)


def test_dot_hooks_pass_source_path_literally_during_apply(harness: HarnessEnv) -> None:
    executable = harness.home / ".local/bin/dot"
    executable.parent.mkdir(parents=True)
    executable.write_text('#!/bin/sh\nprintf \'%s\\n\' "$@" >>"$CALL_LOG"\n')
    executable.chmod(0o755)
    log = harness.home / "calls"
    for name in ("source with spaces", "source 'quoted' $(printf changed)", r"source `printf changed` $UNSET "):
        source = harness.home / name
        source.mkdir()
        shutil.copyfile(ROOT / "run_after_dot-sync.sh", source / "run_after_dot-sync.sh")
        shutil.copyfile(ROOT / "run_after_dot-trust.sh", source / "run_after_dot-trust.sh")
        log.write_text("")
        chezmoi(
            source,
            "apply",
            "--force",
            config=harness.config,
            env={"HOME": str(harness.home), "PATH": os.defpath, "CALL_LOG": str(log)},
        )
        assert log.read_text().splitlines() == [
            "sync",
            "--source",
            str(source),
            "--quiet",
            "trust",
            "all",
            str(source),
        ]


def test_zellij_config_validates_natively() -> None:
    zellij = native_binary("zellij")
    if zellij is None:
        if os.environ.get("CI"):
            pytest.fail("Zellij must be installed in CI via mise.toml")
        pytest.skip("Zellij native validation requires the workstation tool")
    res = subprocess.run(
        [str(zellij), "-c", str(ROOT / "dot_config/zellij/config.kdl"), "setup", "--check"],
        capture_output=True,
        text=True,
        timeout=10,
        check=True,
    )
    assert "[CONFIG FILE]: Well defined." in res.stdout
