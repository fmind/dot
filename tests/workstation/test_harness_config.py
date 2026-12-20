"""Exercise chezmoi config templates, JSON/JSONC merges, Zellij config, trust hook, and harness invariants."""

from __future__ import annotations

import json
import os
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

    # Optional git_personal_signing_key selects a separate personal key when present and fails closed when absent.
    personal_key = harness.home / ".ssh/id_ed25519_signing_fmind"
    harness.config.write_text(
        '[data]\ngit_name = "Ada"\ngit_email = "ada@work.example"\n'
        'git_personal_email = "ada@personal.example"\n'
        'git_personal_signing_key = "~/.ssh/id_ed25519_signing_fmind"\n'
    )
    missing_personal = harness.render("dot_config/git/personal.gitconfig.tmpl", "")
    assert "gpgSign = false" in missing_personal
    personal_key.write_text("personal-fixture\n")
    (harness.home / ".config/git/personal.gitconfig").write_text(
        harness.render("dot_config/git/personal.gitconfig.tmpl", "")
    )
    personal_out = subprocess.run(
        ["git", "-C", str(harness.home / "fmind/project"), "config", "--type=path", "user.signingkey"],
        capture_output=True,
        text=True,
        env=env,
        timeout=10,
        check=True,
    ).stdout
    assert personal_out.strip() == str(personal_key)
    work_out = subprocess.run(
        ["git", "-C", str(harness.home / "work/project"), "config", "--type=path", "user.signingkey"],
        capture_output=True,
        text=True,
        env=env,
        timeout=10,
        check=True,
    ).stdout
    assert work_out.strip() == corp_key


def test_chezmoi_toml_preserves_host_local_data_overrides(harness: HarnessEnv) -> None:
    shutil.copyfile(ROOT / ".chezmoi.toml.tmpl", harness.source / ".chezmoi.toml.tmpl")
    harness.config.write_text(
        '[data]\ngit_name = "Ada"\ngit_email = "ada@work.example"\n'
        'git_personal_email = "ada@personal.example"\ngit_personal_name = "Ada (Personal)"\n'
        'git_personal_signing_key = "~/.ssh/id_ed25519_signing_fmind"\n'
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
    data = tomllib.loads(harness.config.read_text(encoding="utf-8"))["data"]
    assert data["git_personal_name"] == "Ada (Personal)"
    assert data["git_personal_signing_key"] == "~/.ssh/id_ed25519_signing_fmind"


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
