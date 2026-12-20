from __future__ import annotations

import json
from pathlib import Path

import pytest

from fmind_dot.config import Config, PullConfig, TrustConfig
from fmind_dot.errors import DotError
from fmind_dot.process import CommandResult
from fmind_dot.trust import (
    _trust_by_harness,
    agy_installed,
    copilot_installed,
    github_owner,
    pi_installed,
    register_agy_projects,
    run_trust,
)
from tests.fakes import ScriptedRunner, buf, make_state


def _harness_home(home: Path) -> None:
    (home / ".gemini/antigravity-cli").mkdir(parents=True)
    (home / ".gemini/antigravity-cli/settings.json").write_text(json.dumps({"editorMode": "vim"}))
    (home / ".copilot").mkdir(parents=True)
    (home / ".copilot/config.json").write_text("// Copilot CLI config\n" + json.dumps({"account": "kept"}))
    (home / ".pi/agent").mkdir(parents=True)
    for p in home.rglob("*"):
        if p.is_file():
            p.chmod(0o600)


def test_trust_folders_agy_pi_and_idempotency(tmp_path: Path) -> None:
    _harness_home(tmp_path)
    repo, notes = tmp_path / "work/repo", tmp_path / "work/notes"
    (repo / ".git").mkdir(parents=True)
    notes.mkdir()

    changed = _trust_by_harness([repo, notes], home=tmp_path)
    assert set().union(*changed.values()) == {repo, notes}
    assert all(not s for s in _trust_by_harness([repo, notes], home=tmp_path).values())

    assert json.loads((tmp_path / ".gemini/antigravity-cli/settings.json").read_text())["trustedWorkspaces"] == [
        str(repo),
        str(notes),
    ]
    assert (tmp_path / ".gemini/antigravity-cli/settings.json").stat().st_mode & 0o777 == 0o600
    copilot_cfg = tmp_path / ".copilot/config.json"
    raw_copilot = copilot_cfg.read_text()
    assert raw_copilot.startswith("// Copilot CLI config\n")
    assert json.loads(raw_copilot.split("\n", 1)[1]) == {
        "account": "kept",
        "trustedFolders": [str(repo), str(notes)],
    }
    assert copilot_cfg.stat().st_mode & 0o777 == 0o600
    pi_trust = tmp_path / ".pi/agent/trust.json"
    assert json.loads(pi_trust.read_text()) == {str(notes): True, str(repo): True}
    assert pi_trust.stat().st_mode & 0o777 == 0o600

    # Trailing // comment without newline must not comment out the opening JSON brace.
    copilot_cfg.write_text("// Copilot CLI config (no trailing newline)")
    _trust_by_harness([repo], home=tmp_path)
    rewritten = copilot_cfg.read_text()
    assert rewritten.startswith("// Copilot CLI config (no trailing newline)\n{")
    assert json.loads(rewritten.split("\n", 1)[1]) == {"trustedFolders": [str(repo)]}
    assert _trust_by_harness([repo], home=tmp_path)["copilot"] == set()


def test_register_agy_projects(tmp_path: Path) -> None:
    home = tmp_path.resolve()
    reg = home / ".gemini/config/projects"
    reg.mkdir(parents=True)
    chezmoi, existing = home / ".local/share/chezmoi", home / "work/existing"
    (chezmoi / ".git").mkdir(parents=True)
    (existing / ".git").mkdir(parents=True)
    (reg / "other.json").write_text(
        json.dumps({"projectResources": {"resources": [{"gitFolder": {"folderUri": existing.as_uri()}}]}})
    )
    assert register_agy_projects([chezmoi, existing], ["~/.local/share/chezmoi", "~/work/*"], home=home) == [chezmoi]
    payload = json.loads((reg / "local-fmind-dot.json").read_text())
    assert payload["name"] == "fmind/dot"
    assert payload["projectResources"]["resources"][0]["folderUri"] == chezmoi.as_uri()
    assert register_agy_projects([chezmoi], ["~/.local/share/chezmoi"], home=home) == []

    # Distinct repos whose normalized slugs collide both register with deterministic disambiguation.
    dash, under = home / "work/my-repo", home / "work/my_repo"
    (dash / ".git").mkdir(parents=True)
    (under / ".git").mkdir(parents=True)
    assert register_agy_projects([dash, under], ["~/work/*"], home=home) == [dash, under]
    assert (reg / "local-work-my-repo.json").is_file()
    extra = list(reg.glob("local-work-my-repo-*.json"))
    assert len(extra) == 1
    assert json.loads(extra[0].read_text())["projectResources"]["resources"][0]["folderUri"] == under.as_uri()
    assert register_agy_projects([dash, under], ["~/work/*"], home=home) == []

    # Trailing slash or symlinked folderUri in existing registry deduplicates against canonical path.
    trailing = home / "work/trailing"
    (trailing / ".git").mkdir(parents=True)
    alias_link = home / "work/trailing-alias"
    alias_link.symlink_to(trailing, target_is_directory=True)
    (reg / "trailing.json").write_text(
        json.dumps({"projectResources": {"resources": [{"folderUri": f"{alias_link.as_uri()}/"}]}})
    )
    assert register_agy_projects([trailing], ["~/work/*"], home=home) == []


@pytest.mark.parametrize(
    ("origin", "expected"),
    [
        ("https://github.com/fmind/dot/", "fmind"),
        ("https://user@github.com:443/Fmind/dot", "Fmind"),
        ("ssh://git@github.com:22/fmind/dot", "fmind"),
        ("git@github.com:fmind/dot", "fmind"),
        ("https://gitlab.com/fmind/dot", None),
        ("https://evil.example?@github.com/fmind/dot", None),
        ("https://evil.example#@github.com/fmind/dot", None),
        ("https://evil.example\\@github.com/fmind/dot", None),
        ("ssh://evil.example?@github.com/fmind/dot", None),
        pytest.param("https://user:" + "fixture@github.com/fmind/dot", None, id="user-password-url"),
        ("https://github.com:8443/fmind/dot", None),
        ("https://github.com:bad/fmind/dot", None),
        ("https://[bad/fmind/dot", None),
        ("https://github.com/fmind/dot?ref=main", None),
        ("evil?@github.com:fmind/dot", None),
        ("https://attacker.example@extra@github.com/fmind/dot", None),
        ("ssh://user@attacker.example@github.com/fmind/dot", None),
        ("https://@github.com/fmind/dot", None),
        ("https://github.com:/fmind/dot", None),
        ("https://github.com:0443/fmind/dot", None),
    ],
)
def test_github_owner_parses_urls(origin: str, expected: str | None) -> None:
    assert github_owner(origin) == expected


def test_run_trust_explicit_all_and_empty_state(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    home, plain = tmp_path / "home", tmp_path / "plain"
    home.mkdir()
    plain.mkdir()
    monkeypatch.setenv("HOME", str(home))
    state = make_state()
    run_trust(state, [str(plain)])
    assert "No agent harness state found" in buf(state.stdout)

    _harness_home(home)
    ws = home / "work"
    owned, foreign = ws / "owned", ws / "foreign"
    (owned / ".git").mkdir(parents=True)
    (foreign / ".git").mkdir(parents=True)
    (home / ".local/share/chezmoi/.git").mkdir(parents=True)
    runner = ScriptedRunner(
        {"git"},
        run=lambda cmd, cwd, _i, _c: (
            CommandResult("https://github.com/fmind/r\n" if cwd == owned else "https://github.com/other/r\n", "", 0)
            if cmd[:3] == ["git", "remote", "get-url"]
            else CommandResult(str(cwd or ws) + "\n", "", 0)
        ),
    )
    cfg = Config(
        pull=PullConfig(directories=[str(ws)]),
        trust=TrustConfig(github_owners=["fmind"], agy_projects=["~/.local/share/chezmoi"]),
    )
    st = make_state(runner, cfg)
    run_trust(st, [str(plain), "all"])
    out = buf(st.stdout)
    assert f"+ {plain}: trusted in" in out
    assert f"+ {ws}: trusted in" not in out
    assert f"+ {owned}: trusted in" in out
    assert f"- {foreign}: skipped" in out
    agy = json.loads((home / ".gemini/antigravity-cli/settings.json").read_text())
    assert str(ws) not in agy["trustedWorkspaces"]
    assert str(owned) in agy["trustedWorkspaces"]
    assert str(foreign) not in agy["trustedWorkspaces"]
    copilot_text = (home / ".copilot/config.json").read_text()
    copilot_cfg = json.loads(copilot_text.split("\n", 1)[1])
    assert str(ws) not in copilot_cfg["trustedFolders"]
    assert str(owned) in copilot_cfg["trustedFolders"]
    assert str(foreign) not in copilot_cfg["trustedFolders"]
    pi_trust = json.loads((home / ".pi/agent/trust.json").read_text())
    assert str(ws) not in pi_trust
    assert pi_trust[str(owned)] is True
    assert str(foreign) not in pi_trust
    assert f"+ {owned}: trusted in agy, copilot, pi" in out

    st2 = make_state(runner, cfg)
    run_trust(st2, ["all"])
    assert "✓ " in buf(st2.stdout)


def test_trust_rejects_home_ancestors_symlinks_and_corrupt_json(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    home, outside = tmp_path / "home", tmp_path / "outside"
    home.mkdir()
    outside.mkdir()
    monkeypatch.setenv("HOME", str(home))
    for bad in (home, home.parent):
        with pytest.raises(DotError, match="contains the home directory"):
            run_trust(make_state(), [str(bad)])
    with pytest.raises(DotError, match="not a directory"):
        run_trust(make_state(), [str(tmp_path / "missing")])

    (home / ".gemini").symlink_to(outside, target_is_directory=True)
    with pytest.raises(DotError, match="refusing symlinked"):
        agy_installed(home)
    (home / ".gemini").unlink()

    (home / ".copilot").symlink_to(outside, target_is_directory=True)
    with pytest.raises(DotError, match="refusing symlinked"):
        copilot_installed(home)
    (home / ".copilot").unlink()

    (home / ".pi").symlink_to(outside, target_is_directory=True)
    with pytest.raises(DotError, match="refusing symlinked"):
        pi_installed(home)
    (home / ".pi").unlink()

    pi_dir = home / ".pi/agent"
    pi_dir.mkdir(parents=True)
    pi_trust = pi_dir / "trust.json"
    pi_trust.write_text('{"/repo": "yes"}')
    with pytest.raises(DotError, match="must map paths to booleans"):
        _trust_by_harness([tmp_path], home=home)
    pi_trust.unlink()

    agy_dir = home / ".gemini/antigravity-cli"
    agy_dir.mkdir(parents=True)
    agy_settings = agy_dir / "settings.json"
    agy_settings.symlink_to(outside / "s.json")
    with pytest.raises(DotError, match="refusing symlinked trust file"):
        _trust_by_harness([tmp_path], home=home)
    agy_settings.unlink()

    agy_settings.write_bytes(b"\xff")
    with pytest.raises(DotError, match="not valid UTF-8"):
        _trust_by_harness([tmp_path], home=home)

    agy_settings.write_text("[]")
    with pytest.raises(DotError, match="existing configuration must be an object"):
        _trust_by_harness([tmp_path], home=home)

    agy_settings.write_text('{"trustedWorkspaces": {}}')
    with pytest.raises(DotError, match="trustedWorkspaces must be a JSON array"):
        _trust_by_harness([tmp_path], home=home)

    # Corrupt settings.json must fail before creating Remote Control project entries.
    reg = home / ".gemini/config/projects"
    reg.mkdir(parents=True)
    repo = home / "work/repo"
    (repo / ".git").mkdir(parents=True)
    cfg = Config(trust=TrustConfig(github_owners=["fmind"], agy_projects=["~/work/*"]))
    with pytest.raises(DotError, match="trustedWorkspaces must be a JSON array"):
        run_trust(make_state(config=cfg), [str(repo)])
    assert list(reg.glob("*.json")) == []


def test_trust_check_verifies_all_installed_harnesses_without_writing(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    from fmind_dot.errors import UsageError

    home = tmp_path / "home"
    home.mkdir()
    repo = home / "work/repo"
    (repo / ".git").mkdir(parents=True)
    monkeypatch.setenv("HOME", str(home))

    with pytest.raises(UsageError, match="cannot combine --check with 'all'"):
        run_trust(make_state(), ["all"], check_only=True)

    # No harness state installed fails closed.
    with pytest.raises(SystemExit) as stopped:
        run_trust(make_state(), [str(repo)], check_only=True)
    assert stopped.value.code == 1

    # Missing pi trust.json while .pi/agent exists must fail closed (never escalate trust).
    _harness_home(home)
    (home / ".gemini/antigravity-cli/settings.json").write_text(json.dumps({"trustedWorkspaces": [str(repo)]}))
    (home / ".copilot/config.json").write_text(f'// header\n{{"trustedFolders": ["{repo}"]}}\n')
    with pytest.raises(SystemExit) as stopped:
        run_trust(make_state(), [str(repo)], check_only=True)
    assert stopped.value.code == 1
    assert not (home / ".pi/agent/trust.json").exists()

    # Relative path in Copilot must not satisfy check.
    (home / ".pi/agent/trust.json").write_text(json.dumps({str(repo): True}))
    (home / ".copilot/config.json").write_text('{"trustedFolders": ["."]}')
    with pytest.raises(SystemExit) as stopped:
        run_trust(make_state(), [str(repo)], check_only=True)
    assert stopped.value.code == 1

    # Trusted across all three installed harnesses passes cleanly.
    (home / ".copilot/config.json").write_text(
        f'/* c */\n{{\n  "trustedFolders": [\n    "{repo}", // inline\n  ],\n}}\n'
    )
    st = make_state()
    run_trust(st, [str(repo)], check_only=True)
    assert "trusted in agy, copilot, pi" in buf(st.stdout)


def test_update_trusted_list_deduplicates_resolved_symlink_aliases(tmp_path: Path) -> None:
    real_repo = tmp_path / "real"
    real_repo.mkdir()
    alias = tmp_path / "alias"
    alias.symlink_to(real_repo, target_is_directory=True)
    settings = tmp_path / "settings.json"
    settings.write_text(json.dumps({"trustedWorkspaces": [str(alias)]}), encoding="utf-8")

    from fmind_dot.trust import _update_trusted_list

    changed = _update_trusted_list(settings, "trustedWorkspaces", [str(real_repo.resolve())], home=tmp_path)
    assert changed == []
    assert json.loads(settings.read_text(encoding="utf-8"))["trustedWorkspaces"] == [str(alias)]
