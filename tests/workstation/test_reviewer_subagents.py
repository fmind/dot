"""Validate canonical reviewer supagents security invariants and read-only host compilation."""

from __future__ import annotations

import os
import re
import subprocess
import sys
import tomllib
from pathlib import Path
from typing import Any

import yaml
from yaml.constructor import ConstructorError
from yaml.resolver import BaseResolver

from repo_helpers import ROOT


class _UniqueKeySafeLoader(yaml.SafeLoader):
    """YAML SafeLoader that rejects duplicate mapping keys."""


def _construct_unique_mapping(
    loader: _UniqueKeySafeLoader, node: yaml.MappingNode, deep: bool = False
) -> dict[Any, Any]:
    mapping: dict[Any, Any] = {}
    for key_node, value_node in node.value:
        key = loader.construct_object(key_node, deep=deep)
        if key in mapping:
            raise ConstructorError(
                "while constructing a mapping", node.start_mark, f"duplicate key {key!r}", key_node.start_mark
            )
        mapping[key] = loader.construct_object(value_node, deep=deep)
    return mapping


_UniqueKeySafeLoader.add_constructor(BaseResolver.DEFAULT_MAPPING_TAG, _construct_unique_mapping)


def _read_utf8(path: Path, rel: str) -> tuple[str | None, list[str]]:
    raw = path.read_bytes()
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        return None, [f"{rel}: is not UTF-8"]
    for ch in text:
        code = ord(ch)
        if (code < 0x20 and ch not in "\t\n\r") or 0x7F <= code <= 0x9F:
            return None, [f"{rel}: unsafe control character U+{code:04X}"]
    return text, []


EXPECTED_REVIEWERS = frozenset(p.stem for p in (ROOT / "dot_agents/supagents").glob("fmind-review-*.md"))
EXPECTED_GLOBAL_TARGETS: dict[str, tuple[str, str]] = {
    "AGY": ("~/.gemini/config/agents", ".md"),
    "COPILOT": ("~/.copilot/agents", ".agent.md"),
    "PI": ("~/.pi/agent/agents", ".md"),
}
ALLOWED_READ_ONLY_TOOLS: dict[str, frozenset[str]] = {
    "AGY": frozenset({"view_file", "finish"}),
    "COPILOT": frozenset({"read", "search"}),
    "PI": frozenset({"read", "grep", "find", "ls"}),
}
WEB_REVIEWERS = frozenset({"fmind-review-factcheck"})
AGY_WEB_TOOLS = frozenset({"view_file", "search_web", "finish"})
REVIEWER_REF_RE = re.compile(r"\bfmind-review-[a-z0-9]+(?:-[a-z0-9]+)*\b")
INLINE_URL_RE = re.compile(r"https?://[^\s`\"')>]+", flags=re.IGNORECASE)
RAW_HTML_LINK_RE = re.compile(r"<(?:img|a)\b", flags=re.IGNORECASE)
INLINE_CODE_RE = re.compile(r"`[^`]*`")


def _split_frontmatter(path: Path) -> tuple[dict[str, Any], str]:
    assert not path.is_symlink(), f"{path}: symlinks are forbidden"
    rel = str(path.relative_to(ROOT)) if path.is_relative_to(ROOT) else str(path)
    text, errors = _read_utf8(path, rel)
    assert not errors, f"{path}: {errors}"
    assert text is not None
    lines = text.splitlines()
    assert lines[:1] == ["---"], f"{path}: missing opening YAML delimiter"
    closing = lines.index("---", 1)
    metadata = yaml.load("\n".join(lines[1:closing]), Loader=_UniqueKeySafeLoader)  # noqa: S506 - SafeLoader subclass
    assert isinstance(metadata, dict), f"{path}: expected YAML mapping"
    return metadata, "\n".join(lines[closing + 1 :]).strip()


def _assert_safe_body(name: str, body: str) -> None:
    domain = body.split("## Output Contract", 1)[0]
    assert not INLINE_URL_RE.search(domain), f"{name}: inline URL forbidden"
    assert not RAW_HTML_LINK_RE.search(INLINE_CODE_RE.sub("", domain)), f"{name}: raw HTML link/image forbidden"
    if "fmind-review-" in name:
        assert not (set(REVIEWER_REF_RE.findall(domain)) - EXPECTED_REVIEWERS)


def test_canonical_reviewer_sources_and_template_invariants() -> None:
    assert EXPECTED_REVIEWERS
    source_dir = ROOT / "dot_agents/supagents"
    entries = sorted(source_dir.rglob("*"))
    assert all(not p.is_symlink() and p.is_file() and p.parent == source_dir for p in entries)

    for path in entries:
        meta, body = _split_frontmatter(path)
        _assert_safe_body(path.stem, body)
        if not path.name.startswith("_"):
            assert meta.get("name") == path.stem
            assert isinstance(meta.get("description"), str)
            assert 1 <= len(meta["description"].strip()) <= 200

    tmeta, tbody = _split_frontmatter(ROOT / "skills/subagent/templates/reviewer.md")
    assert tmeta["AGY"]["commandExecutionPolicy"] == "off"
    assert tmeta["AGY"]["inheritMcp"] is False
    assert set(tmeta["AGY"]["tools"]) <= ALLOWED_READ_ONLY_TOOLS["AGY"]
    _assert_safe_body("reviewer.md", tbody)


def test_supagents_compiles_read_only_to_global_targets(tmp_path: Path) -> None:
    build = subprocess.run(
        [
            sys.executable,
            "-m",
            "supagents",
            "build",
            "--strict",
            "--global",
            "--source-dir",
            "dot_agents/supagents",
        ],
        cwd=ROOT,
        env={**os.environ, "HOME": str(tmp_path)},
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    assert build.returncode == 0, build.stdout + build.stderr

    for host, (raw_dir, suffix) in EXPECTED_GLOBAL_TARGETS.items():
        files = sorted(Path(raw_dir.replace("~", str(tmp_path), 1)).glob("*"))
        assert {p.name.removesuffix(suffix) for p in files} == EXPECTED_REVIEWERS
        for path in files:
            stem = path.name.removesuffix(suffix)
            fm, body = _split_frontmatter(path)
            assert fm.get("name") == stem
            tools = fm.get("tools", [])
            assert isinstance(tools, list), f"{host}/{path.name}: tools must be a list"
            assert tools, f"{host}/{path.name}: missing tools"
            allowed = AGY_WEB_TOOLS if (host == "AGY" and stem in WEB_REVIEWERS) else ALLOWED_READ_ONLY_TOOLS[host]
            assert set(tools) <= allowed, f"{host}/{path.name}: unexpected tools {tools}"
            if host == "AGY":
                assert fm.get("commandExecutionPolicy") == "off"
                assert fm.get("inheritMcp") is False
                assert fm.get("excludeDefaultComponents") is True
                assert fm.get("inheritCustomizations") is False
            _assert_safe_body(f"{host}/{path.name}", body)


def test_supagents_lockfile_pins_match_between_uv_and_global_mise() -> None:
    uv_lock = tomllib.loads((ROOT / "tests/uv.lock").read_text(encoding="utf-8"))
    uv_versions = [pkg["version"] for pkg in uv_lock["package"] if pkg.get("name") == "supagents"]
    mise_lock = tomllib.loads((ROOT / "dot_config/mise/mise.lock").read_text(encoding="utf-8"))
    mise_versions = [entry["version"] for entry in mise_lock["tools"]["pypi:supagents"]]
    assert len(uv_versions) == 1
    assert len(mise_versions) == 1
    assert uv_versions == mise_versions
