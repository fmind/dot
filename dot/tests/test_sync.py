from __future__ import annotations

import json
import shlex
from pathlib import Path
from typing import Any

import pytest

from fmind_dot.cli import app
from fmind_dot.errors import DotError
from fmind_dot.sync import merge_spec, parse_json_object, sync_configs
from tests.fakes import CliRunner


def _write_spec(directory: Path, name: str, payload: dict[str, Any]) -> Path:
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / name
    path.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")
    return path


def test_parse_json_and_jsonc_handles_comments_commas_and_errors(tmp_path: Path) -> None:
    target = tmp_path / "settings.json"
    assert parse_json_object("   \n", target) == {}
    jsonc = (
        "// top comment\n"
        "{\n"
        '  /* block comment */ "url": "https://example.com/a//b/*c*/",\n'
        '  "escaped": "quote \\" // not a comment",\n'
        '  "arr": [1, 2,],\n'
        '  "big": 9007199254740993,\n'
        "}\n"
    )
    parsed = parse_json_object(jsonc, target, fmt="jsonc")
    assert parsed == {
        "url": "https://example.com/a//b/*c*/",
        "escaped": 'quote " // not a comment',
        "arr": [1, 2],
        "big": 9007199254740993,
    }
    with pytest.raises(DotError, match="invalid JSON"):
        parse_json_object(jsonc, target, fmt="json")
    with pytest.raises(DotError, match="unterminated block comment"):
        parse_json_object('{"a": /* unfinished', target, fmt="jsonc")
    for bad in ('{"unfinished":', "[]", "null", '"string"'):
        with pytest.raises(DotError):
            parse_json_object(bad, target, fmt="jsonc")


def test_merge_spec_precedence_union_env_tokens_and_convergence(tmp_path: Path) -> None:
    home = tmp_path / "home with spaces"
    home.mkdir()
    spec = _write_spec(
        tmp_path / "configs",
        "sample.json",
        {
            "target": "~/.demo/settings.json",
            "mode": "0600",
            "defaults": {"model": "auto", "nested": {"keep": 1, "override": "default"}},
            "managed": {
                "nested": {"override": "managed"},
                "cmd": "${python3} -I -S ${sh:~/.demo/run.py}",
                "dir": "${path:~/.demo/bin}",
                "flag": True,
            },
            "union": {"nested": {"allow": ["a", "b"]}},
            "unset": ["stale.key", "nested.drop"],
            "env_managed": [
                {
                    "when": "DEMO_PROJECT",
                    "managed": {
                        "cloud": {
                            "project": "${env:DEMO_PROJECT}",
                            "location": "${env:DEMO_LOCATION:-global}",
                        }
                    },
                }
            ],
        },
    )

    # Fresh merge applies defaults, managed, and union.
    rendered, status = merge_spec(spec, "", home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3")
    assert status == "changed"
    assert rendered is not None
    fresh = json.loads(rendered)
    assert fresh["model"] == "auto"
    assert fresh["nested"] == {"keep": 1, "override": "managed", "allow": ["a", "b"]}
    assert shlex.split(fresh["cmd"]) == ["/usr/bin/python3", "-I", "-S", str(home / ".demo/run.py")]
    assert fresh["dir"] == str(home / ".demo/bin")
    assert "cloud" not in fresh

    # Converged host formatting survives untouched (including 64-bit integer precision).
    converged_obj = dict(reversed(fresh.items()))
    converged_obj["hostCounter"] = 9007199254740993
    host_text = json.dumps(converged_obj, indent=4)
    assert merge_spec(spec, host_text, home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3") == (
        None,
        "ok",
    )

    # Bool vs int mismatch (1 vs True) triggers an update instead of falsely converging.
    int_instead_of_bool = dict(converged_obj, flag=1)
    fixed, fixed_status = merge_spec(
        spec, json.dumps(int_instead_of_bool), home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3"
    )
    assert fixed_status == "changed"
    assert fixed is not None
    assert json.loads(fixed)["flag"] is True

    # Env override requires the gating variable and stays JSON-safe with quotes.
    assert merge_spec(
        spec, host_text, home=home, env={"DEMO_LOCATION": "ignored"}, os_name="linux", python3_bin="/usr/bin/python3"
    ) == (None, "ok")
    env_rendered, env_status = merge_spec(
        spec,
        host_text,
        home=home,
        env={"DEMO_PROJECT": 'proj-"quote'},
        os_name="linux",
        python3_bin="/usr/bin/python3",
    )
    assert env_status == "changed"
    assert env_rendered is not None
    assert json.loads(env_rendered)["cloud"] == {"project": 'proj-"quote', "location": "global"}

    # Union preserves defaults/managed and existing order, deduplicates; unset removes dotted keys and prunes empty parents.
    defaults_union = _write_spec(
        tmp_path / "configs",
        "union-defaults.json",
        {
            "target": "~/.demo/union.json",
            "defaults": {"items": ["d1"]},
            "managed": {"group": {"fixed": ["m1"]}},
            "union": {"items": ["u1"], "group": {"fixed": ["u2"]}},
        },
    )
    du_rendered, _ = merge_spec(defaults_union, "", home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3")
    assert du_rendered is not None
    assert json.loads(du_rendered) == {"items": ["d1", "u1"], "group": {"fixed": ["m1", "u2"]}}

    existing = json.dumps({"nested": {"allow": ["z", "a", "z"], "drop": True}, "stale": {"key": 1}})
    u_rendered, _ = merge_spec(spec, existing, home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3")
    assert u_rendered is not None
    u_data = json.loads(u_rendered)
    assert u_data["nested"]["allow"] == ["z", "a", "b"]
    assert "drop" not in u_data["nested"]
    assert "stale" not in u_data
    union_only = _write_spec(
        tmp_path / "configs", "union-only.json", {"target": "~/.demo/u.json", "union": {"nested": {"allow": ["a"]}}}
    )
    with pytest.raises(DotError, match=r"nested must be an object"):
        merge_spec(
            union_only, json.dumps({"nested": []}), home=home, env={}, os_name="linux", python3_bin="/usr/bin/python3"
        )
    with pytest.raises(DotError, match=r"nested\.allow must be an array"):
        merge_spec(
            spec,
            json.dumps({"nested": {"allow": {}}}),
            home=home,
            env={},
            os_name="linux",
            python3_bin="/usr/bin/python3",
        )


def test_sync_configs_filters_permissions_symlinks_and_validation(tmp_path: Path) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    _write_spec(source / "configs", "01-main.json", {"target": "~/.app/settings.json", "managed": {"a": 1}})
    _write_spec(
        source / "configs",
        "02-optional.json",
        {"target": "~/.app/optional.json", "only_if_exists": True, "managed": {"b": 2}},
    )
    _write_spec(
        source / "configs",
        "03-mac.json",
        {"target": "~/.app/mac.json", "os": "darwin", "managed": {"c": 3}},
    )

    first = sync_configs(source, home=home, env={}, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in first] == [
        ("01-main.json", "changed"),
        ("02-optional.json", "skipped"),
        ("03-mac.json", "skipped"),
    ]
    main_target = home / ".app/settings.json"
    assert main_target.stat().st_mode & 0o777 == 0o600
    assert main_target.parent.stat().st_mode & 0o777 == 0o700
    assert not (home / ".app/optional.json").exists()
    assert not (home / ".app/mac.json").exists()

    # Second run is converged.
    second = sync_configs(source, home=home, env={}, os_name="linux", write=True)
    assert [(r.spec, r.status) for r in second] == [
        ("01-main.json", "ok"),
        ("02-optional.json", "skipped"),
        ("03-mac.json", "skipped"),
    ]

    # Mode drift on converged content is detected and repaired without rewriting JSONC bytes.
    jsonc_source = tmp_path / "jsonc-source"
    _write_spec(
        jsonc_source / "configs",
        "jsonc.json",
        {"target": "~/.app/jsonc.json", "format": "jsonc", "mode": "0600", "managed": {"k": 1}},
    )
    jsonc_target = home / ".app/jsonc.json"
    commented = '// keep me\n{\n  "k": 1,\n}\n'
    jsonc_target.write_text(commented, encoding="utf-8")
    jsonc_target.chmod(0o644)
    checked = sync_configs(jsonc_source, home=home, env={}, os_name="linux", write=False)
    assert checked[0].status == "changed"
    assert "0644 -> 0600" in checked[0].reason
    assert "0644 -> 0600" in checked[0].diff
    assert jsonc_target.stat().st_mode & 0o777 == 0o644
    repaired = sync_configs(jsonc_source, home=home, env={}, os_name="linux", write=True)
    assert repaired[0].status == "changed"
    assert jsonc_target.stat().st_mode & 0o777 == 0o600
    assert jsonc_target.read_text(encoding="utf-8") == commented
    assert sync_configs(jsonc_source, home=home, env={}, os_name="linux", write=False)[0].status == "ok"

    # Symlinked target file and symlinked ancestor directories are refused without writing outside $HOME.
    outside = tmp_path / "outside.json"
    outside.write_text("{}\n", encoding="utf-8")
    main_target.unlink()
    main_target.symlink_to(outside)
    with pytest.raises(DotError, match="refusing symlinked config file"):
        sync_configs(source, home=home, env={}, os_name="linux", write=True)
    main_target.unlink()

    outside_dir = tmp_path / "outside-dir"
    outside_dir.mkdir()
    link_source = tmp_path / "link-source"
    _write_spec(link_source / "configs", "nested.json", {"target": "~/.link/sub/cfg.json", "managed": {"x": 1}})
    (home / ".link").symlink_to(outside_dir)
    for write_flag in (False, True):
        with pytest.raises(DotError, match="refusing symlinked config directory"):
            sync_configs(link_source, home=home, env={}, os_name="linux", write=write_flag)
    assert not (outside_dir / "sub").exists()
    (home / ".link").unlink()

    (home / ".link").mkdir()
    (home / ".link/sub").symlink_to(outside_dir)
    for write_flag in (False, True):
        with pytest.raises(DotError, match="refusing symlinked config directory"):
            sync_configs(link_source, home=home, env={}, os_name="linux", write=write_flag)
    assert not (outside_dir / "cfg.json").exists()
    (home / ".link/sub").unlink()

    # Unknown spec keys, invalid field types, and escaping paths fail closed.
    bad_source = tmp_path / "bad"
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "bogus": True})
    with pytest.raises(DotError, match="unknown spec keys"):
        sync_configs(bad_source, home=home, env={}, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "os": ["darwin"]})
    with pytest.raises(DotError, match="unsupported os filter"):
        sync_configs(bad_source, home=home, env={}, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "format": 123})
    with pytest.raises(DotError, match="unsupported config format"):
        sync_configs(bad_source, home=home, env={}, os_name="linux", write=False)
    _write_spec(bad_source / "configs", "bad.json", {"target": "~/../escape.json"})
    with pytest.raises(DotError, match="escapes home"):
        sync_configs(bad_source, home=home, env={}, os_name="linux", write=False)
    for bad_unset in ("permissions.deny", [""], ["permissions..deny"]):
        _write_spec(bad_source / "configs", "bad.json", {"target": "~/.x.json", "unset": bad_unset})
        with pytest.raises(DotError, match="unset must be an array of dotted key paths"):
            sync_configs(bad_source, home=home, env={}, os_name="linux", write=False)


def test_sync_cli_diff_check_apply_json_and_usage_errors(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    home = tmp_path / "home"
    source = tmp_path / "source"
    home.mkdir()
    monkeypatch.setenv("HOME", str(home))
    _write_spec(source / "configs", "app.json", {"target": "~/.app/config.json", "managed": {"k": "v"}})

    runner = CliRunner()
    # Conflicting flags exit 2.
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff", "--json"]).exit_code == 2
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff", "--quiet"]).exit_code == 2

    # --diff is read-only and prints a unified diff.
    diff_res = runner.invoke(app, ["sync", "--source", str(source), "--diff"])
    assert diff_res.exit_code == 0
    assert '+  "k": "v"' in diff_res.stdout
    assert not (home / ".app/config.json").exists()

    # --check --json reports drift and exits 1 without writing.
    chk_res = runner.invoke(app, ["sync", "--source", str(source), "--check", "--json"])
    assert chk_res.exit_code == 1
    payload = json.loads(chk_res.stdout)
    assert payload["schema"] == "dot.sync/v1"
    assert payload["changed"] is True
    assert not (home / ".app/config.json").exists()

    # Default apply writes the file; subsequent --check exits 0 and --diff is empty.
    apply_res = runner.invoke(app, ["sync", "--source", str(source)])
    assert apply_res.exit_code == 0
    assert "updated" in apply_res.stdout
    assert json.loads((home / ".app/config.json").read_text(encoding="utf-8")) == {"k": "v"}

    assert runner.invoke(app, ["sync", "--source", str(source), "--check"]).exit_code == 0
    assert runner.invoke(app, ["sync", "--source", str(source), "--diff"]).stdout == ""
    assert runner.invoke(app, ["sync", "--source", str(source), "--quiet"]).stdout == ""

    # --quiet --json trims unchanged specs while preserving the envelope.
    quiet_json = runner.invoke(app, ["sync", "--source", str(source), "--quiet", "--json"])
    assert quiet_json.exit_code == 0
    assert json.loads(quiet_json.stdout)["results"] == []
    assert json.loads(quiet_json.stdout)["changed"] is False

    # Unresolvable --source or CHEZMOI_SOURCE_DIR exits cleanly without a RuntimeError traceback.
    bad_arg = runner.invoke(app, ["sync", "--source", "~no_such_user_fmind_test/chezmoi"])
    assert bad_arg.exit_code == 2
    monkeypatch.setenv("CHEZMOI_SOURCE_DIR", "~no_such_user_fmind_test/chezmoi")
    bad_env = runner.invoke(app, ["sync", "--check"])
    assert bad_env.exit_code == 1


def test_default_python3_avoids_macos_uninstalled_clt_stub(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    import subprocess

    from fmind_dot import sync as sync_module

    sync_module._default_python3.cache_clear()
    monkeypatch.setattr(sync_module.sys, "platform", "darwin")
    real_is_file = Path.is_file

    def _stub_only(self: Path) -> bool:
        if str(self) == "/usr/bin/python3":
            return True
        if str(self) == "/Library/Developer/CommandLineTools/usr/bin/python3":
            return False
        return real_is_file(self)

    monkeypatch.setattr(Path, "is_file", _stub_only)
    monkeypatch.setattr(
        sync_module.subprocess,
        "run",
        lambda *_a, **_kw: subprocess.CompletedProcess([], 2, "", "xcode-select: error\n"),
    )
    assert sync_module._default_python3() == "python3"

    dev = tmp_path / "Xcode.app/Contents/Developer"
    (dev / "usr/bin").mkdir(parents=True)
    (dev / "usr/bin/python3").write_text("", encoding="utf-8")
    sync_module._default_python3.cache_clear()
    monkeypatch.setattr(
        sync_module.subprocess,
        "run",
        lambda *_a, **_kw: subprocess.CompletedProcess([], 0, f"{dev}\n", ""),
    )
    assert sync_module._default_python3() == "/usr/bin/python3"
    sync_module._default_python3.cache_clear()
