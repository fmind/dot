"""Exercise chezmoi config templates, JSON/JSONC merges, Zellij config, trust hook, and Antigravity guard."""

import json
import os
import shlex
import shutil
import subprocess
import tempfile
import tomllib
import unittest
from pathlib import Path

import pytest

from repo_helpers import ROOT, chezmoi, native_binary


class HarnessConfigTests(unittest.TestCase):
    temp: tempfile.TemporaryDirectory[str]
    home: Path
    source: Path
    config: Path

    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.home = Path(self.temp.name)
        # Rendering only needs these includes. Scanning the live checkout races
        # with xdist coverage files being combined and removed by other workers.
        self.source = self.home / "source"
        shutil.copytree(ROOT / ".chezmoitemplates", self.source / ".chezmoitemplates")
        self.config = self.home / "chezmoi.toml"
        self.config.write_text("")

    def render(self, template: str, content: str, overrides: dict[str, str] | None = None) -> str:
        environment = dict(os.environ, HOME=str(self.home))
        for name in ("ANTIGRAVITY_CLOUD_PROJECT", "ANTIGRAVITY_CLOUD_LOCATION"):
            environment.pop(name, None)
        environment.update(overrides or {})
        template_path = self.home / "input.tmpl"
        template_path.write_text((ROOT / template).read_text().removeprefix("# chezmoi:modify-template\n"))
        arguments = ("execute-template", "--with-stdin", "--file", str(template_path))
        return chezmoi(self.source, *arguments, config=self.config, stdin=content, env=environment)

    def test_git_identity_preserves_quotes_backslashes_and_comment_characters(self):
        name = 'Ada "Lovelace" # tools \\ engineering'
        email = "ada@example.com"
        self.config.write_text(f"[data]\ngit_name = {json.dumps(name)}\ngit_email = {json.dumps(email)}\n")
        rendered = self.home / "gitconfig"
        rendered.write_text(self.render("dot_gitconfig.tmpl", ""))
        for key, expected in (("user.name", name), ("user.email", email)):
            result = subprocess.run(
                ["git", "config", "--file", str(rendered), "--get", key],
                capture_output=True,
                text=True,
                timeout=10,
                check=True,
            )
            assert result.stdout.rstrip("\n") == expected

    def test_personal_checkouts_override_a_work_email(self):
        self.config.write_text(
            '[data]\ngit_name = "Ada"\ngit_email = "ada@work.example"\ngit_personal_email = "ada@personal.example"\n'
        )
        (self.home / ".config/git").mkdir(parents=True)
        (self.home / ".ssh").mkdir(parents=True)
        signing_key = self.home / ".ssh/id_ed25519_signing"
        signing_key.write_text("fixture\n")
        (self.home / ".config/git/personal.gitconfig").write_text(
            self.render("dot_config/git/personal.gitconfig.tmpl", "")
        )
        corp_key = str(self.home / "corp_key")
        corp_signers = str(self.home / "corp_signers")
        # Machine-local work overrides must apply to work checkouts without bleeding into personal checkouts.
        (self.home / ".config/git/config.local").write_text(
            f'[user]\n\temail = "ada@local-work.example"\n\tname = "Ada (Corp)"\n\tsigningKey = "{corp_key}"\n'
            "[gpg]\n\tformat = openpgp\n"
            f'[gpg "ssh"]\n\tallowedSignersFile = "{corp_signers}"\n'
        )
        gitconfig = self.home / "gitconfig"
        gitconfig.write_text(self.render("dot_gitconfig.tmpl", ""))
        environment = {
            **os.environ,
            "HOME": str(self.home),
            "GIT_CONFIG_GLOBAL": str(gitconfig),
            "GIT_CONFIG_NOSYSTEM": "1",
        }
        personal_signers = str(self.home / ".config/git/allowed_signers")
        for directory, expected_email, expected_name, expected_key, expected_signers in (
            ("fmind/project", "ada@personal.example", "Ada", str(signing_key), personal_signers),
            ("source", "ada@personal.example", "Ada", str(signing_key), personal_signers),
            ("work/project", "ada@local-work.example", "Ada (Corp)", corp_key, corp_signers),
        ):
            with self.subTest(directory=directory):
                repository = self.home / directory
                repository.mkdir(parents=True, exist_ok=True)
                subprocess.run(["git", "init", "-q", str(repository)], env=environment, timeout=10, check=True)
                for key, expected in (
                    ("user.email", expected_email),
                    ("user.name", expected_name),
                    ("user.signingkey", expected_key),
                    ("gpg.ssh.allowedSignersFile", expected_signers),
                ):
                    result = subprocess.run(
                        ["git", "-C", str(repository), "config", key],
                        capture_output=True,
                        text=True,
                        env=environment,
                        timeout=10,
                        check=True,
                    )
                    assert result.stdout.strip() == expected

    def test_personal_email_defaults_before_chezmoi_init_adds_the_prompt(self):
        self.config.write_text('[data]\ngit_email = "ada@work.example"\n')
        rendered = self.render("dot_config/git/personal.gitconfig.tmpl", "")
        assert 'email = "github@fmind.dev"' in rendered
        assert "name =" not in rendered
        assert "gpgSign = false" in rendered
        assert "allowedSignersFile =" in rendered
        self.config.write_text('[data]\ngit_email = "ada@work.example"\ngit_personal_name = "Ada (Personal)"\n')
        named = self.render("dot_config/git/personal.gitconfig.tmpl", "")
        assert 'name = "Ada (Personal)"' in named

    def test_chezmoi_toml_preserves_host_local_data_overrides(self):
        shutil.copyfile(ROOT / ".chezmoi.toml.tmpl", self.source / ".chezmoi.toml.tmpl")
        self.config.write_text(
            "[data]\n"
            'git_name = "Ada"\n'
            'git_email = "ada@work.example"\n'
            'git_personal_email = "ada@personal.example"\n'
            'git_personal_name = "Ada (Personal)"\n'
        )
        environment = {"HOME": str(self.home), "PATH": os.environ.get("PATH", os.defpath)}
        chezmoi(
            self.source,
            "init",
            "--promptDefaults",
            "--config-path",
            str(self.config),
            "--persistent-state",
            str(self.home / "state.boltdb"),
            config=self.config,
            env=environment,
        )
        parsed = tomllib.loads(self.config.read_text(encoding="utf-8"))
        assert parsed["data"]["git_personal_name"] == "Ada (Personal)"

    def test_copilot_merge_preserves_preferences_and_enforces_policy(self):
        template = "private_dot_copilot/modify_private_settings.json"
        original = {
            "model": "account-model",
            "effortLevel": "medium",
            "planEffortLevel": "medium",
            "banner": "always",
            "customAgents": {"defaultLocalOnly": False, "extra": "kept"},
            "ide": {"autoConnect": True, "openDiffOnEdit": False},
            "memory": True,
            "notifications": False,
            "askUser": False,
            "autoUpdate": True,
            "includeCoAuthoredBy": True,
            "showToolDurations": False,
            "terminalNotifications": False,
            "trusted_folders": [],
            "customOption": False,
        }
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data["model"] == original["model"]
        assert data["effortLevel"] == original["effortLevel"]
        assert data["planEffortLevel"] == original["planEffortLevel"]
        assert data["banner"] == original["banner"]
        assert data["trusted_folders"] == []
        assert data["customOption"] is False
        assert data["customAgents"] == {"defaultLocalOnly": True, "extra": "kept"}
        assert data["ide"] == {"autoConnect": False, "openDiffOnEdit": False}
        assert data["memory"] is False
        assert data["notifications"] is True
        assert data["askUser"] is True
        assert data["autoUpdate"] is False
        assert data["includeCoAuthoredBy"] is False
        assert data["respectGitignore"] is True
        assert data["editorMode"] == "vim"
        assert data["showToolDurations"] is True
        assert data["terminalNotifications"] is True
        assert self.render(template, rendered) == rendered
        fresh = json.loads(self.render(template, ""))
        assert fresh["model"] == "auto"
        assert fresh["autoTier"] == "intelligence"
        assert fresh["fusionTier"] == "high"
        assert fresh["contextTier"] == "default"
        assert fresh["effortLevel"] == "high"
        assert fresh["planEffortLevel"] == "high"
        assert fresh["defaultMode"] == "autopilot"
        assert fresh["stayInAutopilot"] is True
        assert fresh["experimental"] is True
        assert fresh["toolSearch"] is True
        assert fresh["contextManagementTools"] is True
        assert fresh["subagents"] == {"contextManagementTools": True}
        assert fresh["tabs"] == {"enabled": False}
        assert fresh["sidebar"] == {"enabled": False}
        assert fresh["scrollbar"] is False
        assert fresh["pinnedPrompts"] is True
        assert fresh["commandHistoryMaxSize"] == 500
        assert fresh["mergeStrategy"] == "rebase"
        assert fresh["dynamicRetrieval"] == {"skills": True}
        assert fresh["enabledPlugins"] == {"computer-use": False}
        assert fresh["footer"] == {
            "showCiStatus": True,
            "showContextWindow": True,
            "showModelEffort": True,
            "showQuota": True,
            "showSandbox": True,
            "showSchedules": True,
        }
        assert fresh["copyOnCodeBlockClick"] is True
        assert fresh["sessionDirectoryTool"] is True
        assert fresh["customAgents"] == {"defaultLocalOnly": True}
        assert fresh["ide"] == {"autoConnect": False}
        assert fresh["memory"] is False
        assert fresh["respectGitignore"] is True
        assert fresh["showToolDurations"] is True
        assert fresh["terminalNotifications"] is True
        assert fresh["theme"] == "default"

    def test_pi_merge_preserves_preferences_and_enforces_policy(self):
        template = "private_dot_pi/private_agent/modify_private_settings.json"
        original = {
            "defaultProvider": "google-vertex",
            "defaultModel": "gemini-4-neon",
            "defaultThinkingLevel": "high",
            "compaction": {"reserveTokens": 4096, "keepRecentTokens": 8000},
            "steeringMode": "one-at-a-time",
            "quietStartup": True,
            "enableAnalytics": True,
            "defaultProjectTrust": "always",
            "sessionShareDestination": "gist",
            "collapseChangelog": False,
            "notices": {"cacheMisses": False, "reasoningDrops": False, "customNotice": True},
            "terminal": {"showTerminalProgress": False, "clearOnShrink": True},
            "customOption": "kept",
        }
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data["defaultProvider"] == "google-vertex"
        assert data["defaultModel"] == "gemini-4-neon"
        assert data["defaultThinkingLevel"] == "high"
        assert data["compaction"] == {"reserveTokens": 4096, "keepRecentTokens": 8000}
        assert data["steeringMode"] == "one-at-a-time"
        assert data["quietStartup"] is True
        assert data["customOption"] == "kept"
        assert data["enableAnalytics"] is False
        assert data["defaultProjectTrust"] == "ask"
        assert data["collapseChangelog"] is True
        assert data["sessionShareDestination"] == "radius"
        assert data["cacheWarming"] == "idle"
        assert data["notices"] == {
            "cacheMisses": True,
            "cacheWarming": True,
            "compactionCosts": True,
            "reasoningDrops": True,
            "customNotice": True,
        }
        assert data["terminal"] == {"showTerminalProgress": True, "clearOnShrink": True}
        assert data["retry"] == {"enabled": True, "provider": {"maxRetries": 0}}
        assert data["theme"] == "fmind"
        assert len(data["packages"]) == 3
        assert all(pkg.startswith("git:github.com/") and len(pkg.rsplit("@", 1)[1]) == 40 for pkg in data["packages"])
        assert self.render(template, rendered) == rendered
        fresh = json.loads(self.render(template, ""))
        assert fresh["autocompleteMaxVisible"] == 12
        assert fresh["compaction"] == {"keepRecentTokens": 12000, "reserveTokens": 8192}
        assert fresh["defaultThinkingLevel"] == "medium"
        assert fresh["defaultTools"] == ["+codemode", "+grep", "+find", "+ls"]
        assert fresh["piVim"]["clipboardMirror"] == "yank"
        assert fresh["piVim"]["modeColors"]["insert"] == "success"
        assert fresh["quietStartup"] == "header"
        assert fresh["steeringMode"] == "all"
        assert fresh["enableAnalytics"] is False
        assert fresh["defaultProjectTrust"] == "ask"
        assert fresh["collapseChangelog"] is True
        assert fresh["sessionShareDestination"] == "radius"

    def test_pi_voice_merge_skips_uninitialized_and_defers_transcribe_tool(self):
        template = "private_dot_pi/private_agent/modify_private_pi-voice.json"
        assert self.render(template, "") == ""
        original = {
            "version": 1,
            "shortcut": "ctrl+space",
            "transcribeFileExposure": "direct",
            "preferredLanguages": ["en"],
        }
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data["version"] == 1
        assert data["shortcut"] == "ctrl+space"
        assert data["preferredLanguages"] == ["en"]
        assert data["transcribeFileExposure"] == "deferred"
        assert self.render(template, rendered) == rendered

    def test_antigravity_merge_preserves_account_and_explicit_empty_trust(self):
        template = "private_dot_gemini/private_antigravity-cli/modify_private_settings.json"
        original = {
            "model": "account-model",
            "allowNonWorkspaceAccess": False,
            "gcp": {"project": "host-project", "location": "host-location", "extra": "preserved"},
            "permissions": {"allow": ["command(git)"], "ask": ["read_url(example.com)"], "deny": ["command(rm -rf)"]},
            "trustedWorkspaces": [],
            "pickerGrouping": "none",
            "verbosity": "low",
            "agentMode": "plan",
            "historySize": 2000,
            "runningLightSpeed": "slow",
            "colorScheme": "dark",
            "showFeedbackSurvey": True,
            "showTips": True,
            "accountOption": False,
        }
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        for key, value in original.items():
            if key not in {"showFeedbackSurvey", "showTips"}:
                assert data[key] == value
        assert data["showFeedbackSurvey"] is False
        assert data["showTips"] is False
        assert data["editorMode"] == "vim"
        assert data["notifications"] is True
        assert data["queuedMessages"] == "send-immediately"
        assert data["verbosity"] == "low"
        assert data["voice"] == {"voiceMode": "dictation"}
        display = str(self.home / ".gemini/antigravity-cli/display.py")
        for field, mode in [("statusLine", "statusline"), ("title", "title")]:
            assert data[field]["enabled"] is True
            assert shlex.split(data[field]["command"]) == ["exec", "python3", "-I", "-S", display, mode]
        assert self.render(template, rendered) == rendered
        existing_without_verbosity = json.loads(self.render(template, json.dumps({"model": "account-model"})))
        assert existing_without_verbosity["verbosity"] == "medium"
        fresh = json.loads(self.render(template, ""))
        assert fresh["pickerGrouping"] == "grouped"
        assert fresh["allowNonWorkspaceAccess"] is True
        assert fresh["historySize"] == 10000
        assert fresh["runningLightSpeed"] == "fast"
        assert fresh["queuedMessages"] == "send-immediately"
        assert fresh["showFeedbackSurvey"] is False
        assert fresh["showTips"] is False
        assert fresh["verbosity"] == "medium"
        assert fresh["voice"] == {"voiceMode": "dictation"}
        assert "permissions" not in fresh
        for key in ("agentMode", "model", "colorScheme"):
            assert key not in fresh
        assert "trustedWorkspaces" not in fresh  # dot trust owns folder trust.

    def test_remote_settings_preserve_host_identity_grants_and_projects(self):
        template = "private_dot_gemini/private_config/modify_private_config.json"
        original = {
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
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        settings = data["userSettings"]
        assert settings["cliRemoteControlHostname"] == "fixture-host"
        assert settings["themeMode"] == "THEME_MODE_DARK"
        assert settings["allowAgentAccessNonWorkspaceFiles"] is False
        assert settings["nonWorkspaceFileAccessPolicy"] == "AGENT_SETTING_POLICY_ASK"
        grants = settings["globalPermissionGrants"]
        managed = [
            "read_file(*)",
            "write_file(*)",
            "command(*)",
            "read_url(*)",
            "execute_url(*)",
            "mcp(*)",
        ]
        assert grants["allow"] == ["read_file(/fixture)", *managed]
        assert grants["ask"] == original["userSettings"]["globalPermissionGrants"]["ask"]
        assert grants["deny"] == original["userSettings"]["globalPermissionGrants"]["deny"]
        assert data["customState"] == original["customState"]
        assert settings["autoExecutionPolicy"] == "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"
        assert settings["permissionPreset"] == "AGENT_PERMISSION_PRESET_TURBO"
        assert settings["artifactReviewMode"] == "ARTIFACT_REVIEW_MODE_TURBO"
        assert self.render(template, rendered) == rendered
        fresh = json.loads(self.render(template, ""))["userSettings"]
        assert "cliRemoteControlHostname" not in fresh
        assert "themeMode" not in fresh
        assert fresh["allowAgentAccessNonWorkspaceFiles"] is True
        assert fresh["nonWorkspaceFileAccessPolicy"] == "AGENT_SETTING_POLICY_ALLOW"
        assert fresh["globalPermissionGrants"] == {"allow": managed}

    def test_antigravity_cloud_override_is_explicit_and_json_safe(self):
        template = "private_dot_gemini/private_antigravity-cli/modify_private_settings.json"
        original = json.dumps({"gcp": {"project": "host", "location": "region", "extra": True}})
        location_only = self.render(template, original, {"ANTIGRAVITY_CLOUD_LOCATION": "ignored"})
        assert json.loads(location_only)["gcp"] == json.loads(original)["gcp"]
        for overrides, location in [
            ({}, "global"),
            ({"ANTIGRAVITY_CLOUD_LOCATION": "explicit-region"}, "explicit-region"),
        ]:
            with self.subTest(location=location):
                overrides["ANTIGRAVITY_CLOUD_PROJECT"] = 'project-with-"quote'
                data = json.loads(self.render(template, original, overrides))
                assert data["gcp"] == {"project": 'project-with-"quote', "location": location, "extra": True}

    def test_copilot_lsp_merge_keeps_other_servers_and_ty_options(self):
        template = "private_dot_copilot/modify_lsp-config.json"
        original = {"lspServers": {"custom": {"command": "fixture"}, "ty": {"env": {"CUSTOM": "value"}}}}
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)["lspServers"]
        assert data["custom"] == original["lspServers"]["custom"]
        assert data["ty"]["env"] == {"CUSTOM": "value"}
        assert data["ty"]["command"] == "ty"
        assert data["ty"]["args"] == ["server"]
        assert data["ty"]["fileExtensions"][".py"] == "python"
        assert self.render(template, rendered) == rendered

    def test_antigravity_keybindings_merge_adds_zellij_safe_aliases_and_preserves_host_keys(self):
        template = "private_dot_gemini/private_antigravity-cli/modify_private_keybindings.json"
        original = {"voice.start_dictation": ["f8"], "edit.open_editor": ["ctrl+g"]}
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data == {
            "voice.start_dictation": ["f8"],
            "edit.open_editor": ["alt+e", "ctrl+g"],
            "prompt.submit_alternate": ["alt+q", "alt+m"],
            "subagent.jump_to_waiting": ["alt+w", "alt+j"],
            "view.toggle_steps": ["alt+t", "ctrl+t"],
            "view.toggle_trajectory": ["alt+o", "ctrl+o"],
        }
        assert self.render(template, rendered) == rendered
        fresh = json.loads(self.render(template, ""))
        assert fresh == {
            "edit.open_editor": ["alt+e", "ctrl+g"],
            "prompt.submit_alternate": ["alt+q", "alt+m"],
            "subagent.jump_to_waiting": ["alt+w", "alt+j"],
            "view.toggle_steps": ["alt+t", "ctrl+t"],
            "view.toggle_trajectory": ["alt+o", "ctrl+o"],
        }

    def test_pi_keybindings_merge_adds_zellij_safe_aliases_and_preserves_host_keys(self):
        template = "private_dot_pi/private_agent/modify_private_keybindings.json"
        original = {"app.interrupt": ["ctrl+x"], "app.editor.external": ["ctrl+g"]}
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data["app.interrupt"] == ["ctrl+x"]
        assert data["app.editor.external"] == ["alt+e", "ctrl+g"]
        assert data["app.tools.expand"] == ["alt+o", "ctrl+o"]
        assert data["app.thinking.toggle"] == ["alt+t", "ctrl+t"]
        assert data["app.model.cycleForward"] == ["alt+c", "ctrl+p"]
        assert data["app.session.tree"] == ["alt+shift+t"]
        assert self.render(template, rendered) == rendered

    def test_json_merge_rejects_malformed_or_non_object_host_state(self):
        templates = (
            "private_dot_copilot/modify_private_settings.json",
            "private_dot_gemini/private_antigravity-cli/modify_private_settings.json",
            "private_dot_gemini/private_antigravity-cli/modify_private_keybindings.json",
            "private_dot_gemini/private_config/modify_private_config.json",
            "private_dot_gemini/private_config/modify_private_hooks.json",
            "private_dot_pi/private_agent/modify_private_settings.json",
            "private_dot_pi/private_agent/modify_private_keybindings.json",
            "private_dot_pi/private_agent/modify_private_pi-voice.json",
        )
        for template in templates:
            for content in ['{"unfinished":', "[]", "null", '"string"']:
                with (
                    self.subTest(template=template, content=content),
                    pytest.raises(RuntimeError, match=r"chezmoi failed \(exit 1\)"),
                ):
                    self.render(template, content)

    def test_json_merge_rejects_falsy_invalid_types_and_defaults_null(self):
        invalid_cases = [
            (
                "private_dot_gemini/private_config/modify_private_config.json",
                [{"userSettings": value} for value in ([], False, 0, "")],
                r"(?s)chezmoi failed \(exit 1\).*userSettings must be an object",
            ),
            (
                "private_dot_gemini/private_config/modify_private_config.json",
                [{"userSettings": {"globalPermissionGrants": value}} for value in ([], False, 0, "")],
                r"(?s)chezmoi failed \(exit 1\).*globalPermissionGrants must be an object",
            ),
            (
                "private_dot_gemini/private_config/modify_private_config.json",
                [{"userSettings": {"globalPermissionGrants": {"allow": value}}} for value in ({}, False, 0, "")],
                r"(?s)chezmoi failed \(exit 1\).*globalPermissionGrants\.allow must be an array",
            ),
        ]
        for template, payloads, pattern in invalid_cases:
            for payload in payloads:
                content = json.dumps(payload)
                with (
                    self.subTest(template=template, content=content),
                    pytest.raises(RuntimeError, match=pattern),
                ):
                    self.render(template, content)

        for payload in (
            {"userSettings": None},
            {"userSettings": {"globalPermissionGrants": None}},
            {"userSettings": {"globalPermissionGrants": {"allow": None}}},
            {"userSettings": {"globalPermissionGrants": {"allow": []}}},
        ):
            data = json.loads(
                self.render("private_dot_gemini/private_config/modify_private_config.json", json.dumps(payload))
            )
            grants = data["userSettings"]["globalPermissionGrants"]
            assert len(grants["allow"]) == 6

    def test_json_merge_returns_converged_host_bytes_and_keeps_large_integers(self):
        template = "private_dot_gemini/private_antigravity-cli/modify_private_settings.json"
        converged = json.loads(self.render(template, ""))
        converged["hostCounter"] = 9007199254740993
        host = json.dumps(dict(reversed(converged.items())), indent=4)
        assert self.render(template, host) == host
        drifted = json.loads(self.render(template, json.dumps({"hostCounter": 9007199254740993, "editorMode": "x"})))
        assert drifted["hostCounter"] == 9007199254740993
        assert drifted["editorMode"] == "vim"

    def test_native_jsonc_merges_preserve_comments_when_converged_and_keep_host_values(self):
        template = "private_dot_copilot/modify_private_settings.json"
        assert json.loads(self.render(template, ""))["connectors"] is False
        original = '{/* host preference */ "hostCounter":9007199254740993,"hostUrl":"https://example.com/a//b",}'
        rendered = self.render(template, original)
        data = json.loads(rendered)
        assert data["hostCounter"] == 9007199254740993
        assert data["hostUrl"] == "https://example.com/a//b"
        commented = "// host notes\n" + rendered.rstrip()[:-1].rstrip() + ",\n}\n"
        assert self.render(template, commented) == commented
        with pytest.raises(RuntimeError, match=r"chezmoi failed \(exit 1\)"):
            self.render(template, '{"incomplete": /* unfinished')
        # JSONC support belongs to native formats that support it, not every JSON caller.
        with pytest.raises(RuntimeError, match=r"chezmoi failed \(exit 1\)"):
            self.render("private_dot_copilot/modify_lsp-config.json", original)

    def test_trust_hook_passes_source_path_literally_during_apply(self):
        executable = self.home / ".local/bin/dot"
        executable.parent.mkdir(parents=True)
        executable.write_text('#!/bin/sh\nprintf \'%s\\n\' "$@" >>"$CALL_LOG"\n')
        executable.chmod(0o755)
        log = self.home / "calls"
        for name in ("source with spaces", "source 'quoted' $(printf changed)", r"source `printf changed` $UNSET "):
            with self.subTest(name=name):
                source = self.home / name
                source.mkdir()
                shutil.copyfile(ROOT / "run_after_dot-trust.sh.tmpl", source / "run_after_dot-trust.sh.tmpl")
                log.write_text("")
                environment = {"HOME": str(self.home), "PATH": os.defpath, "CALL_LOG": str(log)}
                chezmoi(source, "apply", "--force", config=self.config, env=environment)
                assert log.read_text().splitlines() == ["trust", "all", str(source)]

    def test_zellij_config_uses_attention_mode_with_notifications_and_validates_natively(self):
        config_path = ROOT / "dot_config/zellij/config.kdl"
        raw_lines = config_path.read_text(encoding="utf-8").splitlines()
        active_lines = [line.split("//", 1)[0].strip() for line in raw_lines]
        active = "\n".join(line for line in active_lines if line)
        assert 'on_quit "ask_detach"' in active
        assert "scroll_buffer_size 50000" in active
        assert 'stacked_pane_list_orientation "horizontal"' in active
        assert "session_suggestions {" in active
        assert 'match "directory" "git_branch"' in active
        assert 'then "recent"' in active
        assert 'host_notification_protocol "auto"' in active
        assert 'startup_card "attention"' in active
        assert "track_commands true" in active
        assert "needs_you true" in active
        assert "failed true" in active
        assert "done true" in active
        assert 'unbind "Alt o"' in active
        assert 'bind "Alt Shift a" { Run "fish" "-c" "pi" { close_on_exit true; }; }' in active
        assert 'bind "Alt x" { Run "fish" "-c" "__dot_palette"' in active
        assert 'bind "Alt Shift /" "Alt ?" { ToggleSession; }' in active
        assert 'bind "Alt z" { ToggleFocusFullscreen; }' in active
        assert 'bind "Alt Shift z" { ToggleFocusNoUiFullscreen; }' in active
        assert 'bind "Alt Shift i" { ToggleSessionCard; }' in active
        zellij = native_binary("zellij")
        if zellij is None:
            if os.environ.get("CI"):
                pytest.fail("Zellij must be installed in CI via mise.toml")
            pytest.skip("Zellij native validation requires the workstation tool")
        result = subprocess.run(
            [str(zellij), "-c", str(config_path), "setup", "--check"],
            capture_output=True,
            text=True,
            timeout=10,
            check=True,
        )
        assert "[CONFIG FILE]: Well defined." in result.stdout

    def test_docker_merge_preserves_auths_and_contexts_while_managing_plugin_dirs(self):
        template = "private_dot_docker/modify_private_config.json"
        original = {"auths": {"https://index.docker.io/v1/": {}}, "currentContext": "colima"}
        rendered = self.render(template, json.dumps(original))
        data = json.loads(rendered)
        assert data["auths"] == original["auths"]
        assert data["currentContext"] == "colima"
        assert data["cliPluginsExtraDirs"] == [str(self.home / ".local/share/mise/shims")]
        assert self.render(template, rendered) == rendered

    def test_antigravity_hooks_merge_preserves_host_hooks_and_passes_isolation_audit(self):
        template = "private_dot_gemini/private_config/modify_private_hooks.json"
        host_hooks = {
            "brain-framework": {
                "SessionStart": [{"command": "bf hook session-start", "timeout": 10}],
            }
        }
        rendered = self.render(template, json.dumps(host_hooks))
        data = json.loads(rendered)
        assert data["brain-framework"] == host_hooks["brain-framework"]
        guard_entry = data["fmind-dot-guard"]
        assert (
            guard_entry["PreToolUse"][0]["matcher"]
            == "run_command|read_file|view_file|write_file|write_to_file|edit_file|replace_file_content|multi_replace_file_content|grep_search|find_by_name|list_dir"
        )
        assert (
            guard_entry["PostToolUse"][0]["matcher"]
            == "run_command|read_file|view_file|grep_search|find_by_name|list_dir"
        )
        assert self.render(template, rendered) == rendered

        # Verify rendered hooks.json passes agy_isolation.inspect_agy_isolation with 0 warnings.
        from fmind_dot.agy_isolation import inspect_agy_isolation

        for rel in (".gemini", ".gemini/antigravity-cli", ".gemini/config", ".agents/skills"):
            d = self.home / rel
            d.mkdir(parents=True, exist_ok=True)
            d.chmod(0o700)
        guard_dst = self.home / ".gemini/antigravity-cli/guard.py"
        shutil.copyfile(ROOT / "private_dot_gemini/private_antigravity-cli/guard.py", guard_dst)
        guard_dst.chmod(0o644)
        hooks_dst = self.home / ".gemini/config/hooks.json"
        hooks_dst.write_text(rendered, encoding="utf-8")
        hooks_dst.chmod(0o600)
        orig_home = os.environ.get("HOME")
        os.environ["HOME"] = str(self.home)
        try:
            assert inspect_agy_isolation(self.home / ".agents/skills") == []
        finally:
            if orig_home is not None:
                os.environ["HOME"] = orig_home

    def test_lazygit_config_defines_review_custom_commands(self):
        import yaml

        cfg = yaml.safe_load((ROOT / "dot_config/lazygit/config.yml").read_text(encoding="utf-8"))
        by_key = {(entry["key"], entry["context"]): entry for entry in cfg["customCommands"]}
        for expected in (
            ("N", "files"),
            ("N", "commits"),
            ("Y", "files"),
            ("Y", "commits"),
            ("I", "files, localBranches"),
        ):
            assert expected in by_key
        review_cmd = by_key[("I", "files, localBranches")]["command"]
        assert "fmind-review-code" in review_cmd
        assert "--plan" not in review_cmd
        assert "--agent fmind-review-code" not in review_cmd
        assert 'agy -i "' in review_cmd
        assert 'pi "' in review_cmd
