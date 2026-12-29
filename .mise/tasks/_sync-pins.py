#!/usr/bin/env python3
# MISE description="Sync starter template and workflow version pins from canonical repository pins"
# MISE hide=true
"""Sync non-digest template and workflow pins against canonical repository pins."""

from __future__ import annotations

import os
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib
from dataclasses import dataclass
from pathlib import Path
from typing import Any

STARTER_MISE_FILES = (
    "skills/mise/templates/repo-core.toml",
    "skills/python/references/foundation/templates/mise.toml",
    "skills/go/references/foundation/templates/mise.toml",
    "skills/infra/references/opentofu/templates/mise.toml",
    "skills/docs/references/site/templates/mise.toml",
)
CLOUD_RUN_DEPLOY = "skills/gcloud/references/cloud-run/templates/deploy.yml"
DOCKERFILE_PY = "skills/infra/references/containerize/templates/Dockerfile"
DOCKERFILE_GO = "skills/infra/references/containerize/templates/Dockerfile.go"
DPRINT_TMPL = "skills/mise/templates/dprint.jsonc"

TOML_MIN_VER_RE = re.compile(r'^(min_version\s*=\s*")([^"]+)(")$', re.MULTILINE)
TOML_GO_RE = re.compile(r'^(go\s*=\s*")([^"]+)(")(.*)$')
TOML_PY_RE = re.compile(r'^(python\s*=\s*")([^"]+)(")(.*)$')
TOML_PYPI_PY_RE = re.compile(r'^("pypi:[^"]+"\s*=\s*\{[^}\n]*\bpython\s*=\s*")([^"]+)(".*)$')
TOML_PYVER_RE = re.compile(r'^(python-version\s*=\s*")([^"]+)(")(.*)$')
TOML_SECTION_RE = re.compile(r"^\s*\[([^\]]+)\]\s*$")
GO_MOD_RE = re.compile(r"^(go\s+)(\d+\.\d+)(?:\.\d+)?(\s*)$", re.MULTILINE)
PY_SCRIPT_RE = re.compile(r'^(# requires-python = ">=\s*)(\d+\.\d+)(".*)$', re.MULTILINE)
WF_STEP_RE = re.compile(r"^\s*-\s+")
WF_MISE_VER_RE = re.compile(r'^(\s+min_version:\s*")([^"]+)(")\s*$')
WF_GCLOUD_VER_RE = re.compile(r"^(\s+version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$")
WF_DEPLOY_GCLOUD_RE = re.compile(r"^(\s+gcloud_version:\s*)([0-9]+\.[0-9]+\.[0-9]+)\s*$")
DF_PY_INSTALL_RE = re.compile(r"(uv python install )([0-9]+\.[0-9]+\.[0-9]+)")
DF_UV_DIGEST_RE = re.compile(r"(ghcr\.io/astral-sh/uv:)([0-9]+\.[0-9]+\.[0-9]+)(@sha256:[0-9a-f]{64})")
DF_GO_DIGEST_RE = re.compile(r"(golang:)([0-9]+\.[0-9]+)(-[^\s@]+@sha256:[0-9a-f]{64})")
DPRINT_PLUGINS_RE = re.compile(r'"plugins"\s*:\s*\[.*?\]', re.DOTALL)


@dataclass(frozen=True, slots=True)
class _Pins:
    mise: str
    python: str
    uv: str
    gcloud: str
    go_minor: str
    py_minor: str


def _single_locked_version(lock_doc: dict[str, Any], tool: str) -> str:
    entries = lock_doc.get("tools", {}).get(tool, [])
    if not isinstance(entries, list) or len(entries) != 1 or not isinstance(entries[0], dict):
        raise ValueError(f"expected exactly 1 locked entry for {tool}")
    version = entries[0].get("version")
    if not isinstance(version, str) or not version:
        raise ValueError(f"missing locked version for {tool}")
    return version


def _minor(version: str) -> str:
    parts = version.split(".")
    if len(parts) < 2:
        raise ValueError(f"cannot extract major.minor from {version!r}")
    return f"{parts[0]}.{parts[1]}"


def _load_pins(root: Path) -> _Pins:
    mise_doc = tomllib.loads((root / "mise.toml").read_text(encoding="utf-8"))
    repo_lock = tomllib.loads((root / "mise.lock").read_text(encoding="utf-8"))
    global_lock = tomllib.loads((root / "dot_config/mise/mise.lock").read_text(encoding="utf-8"))
    min_ver = mise_doc.get("min_version", "")
    if not isinstance(min_ver, str) or not min_ver:
        raise ValueError("mise.toml: missing min_version")
    py = _single_locked_version(repo_lock, "python")
    uv = _single_locked_version(repo_lock, "uv")
    go = _single_locked_version(repo_lock, "go")
    gcloud = _single_locked_version(global_lock, "gcloud")
    return _Pins(mise=min_ver, python=py, uv=uv, gcloud=gcloud, go_minor=_minor(go), py_minor=_minor(py))


def _atomic_write(path: Path, content: str) -> None:
    mode = path.stat().st_mode & 0o777
    fd, tmp_name = tempfile.mkstemp(dir=path.parent, prefix=f".{path.name}.")
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(content)
        tmp_path.chmod(mode)
        tmp_path.replace(path)
    except Exception:
        tmp_path.unlink(missing_ok=True)
        raise


def _write_if_changed(root: Path, rel: str, updated: str, orig: str, changed: list[str]) -> None:
    if updated != orig:
        _atomic_write(root / rel, updated)
        changed.append(rel)


def _replace_toml_section(text: str, section: str, pattern: re.Pattern[str], want: str) -> str:
    lines = text.split("\n")
    cur = ""
    for i, line in enumerate(lines):
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        if hdr := TOML_SECTION_RE.match(stripped):
            cur = hdr.group(1).strip()
            continue
        if cur == section and (m := pattern.match(line)) and m.group(2) != want:
            lines[i] = line[: m.start(2)] + want + line[m.end(2) :]
    return "\n".join(lines)


def _sync_workflow_step(text: str, action_prefix: str, pattern: re.Pattern[str], want: str) -> str:
    lines = text.split("\n")
    in_step = False
    step_indent = -1
    for i, line in enumerate(lines):
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))
        if WF_STEP_RE.match(line) and (not in_step or indent <= step_indent):
            in_step = False
            step_indent = indent
        if action_prefix in line:
            in_step = True
            if WF_STEP_RE.match(line) or step_indent < 0:
                step_indent = indent
            continue
        if in_step and (m := pattern.match(line)):
            if m.group(2) != want:
                lines[i] = line[: m.start(2)] + want + line[m.end(2) :]
            in_step = False
    return "\n".join(lines)


def _discover_workflows(root: Path) -> list[str]:
    paths = [p.relative_to(root).as_posix() for p in sorted((root / ".github" / "workflows").glob("*.yml"))]
    for p in sorted((root / "skills").rglob("*.yml")):
        rel = p.relative_to(root).as_posix()
        if "templates" in rel.split("/") and re.search(r"^jobs:", p.read_text(encoding="utf-8"), re.MULTILINE):
            paths.append(rel)
    return sorted(set(paths))


def _sync_language_and_docker(root: Path, pins: _Pins, changed: list[str], reminders: list[str]) -> None:
    edits: tuple[tuple[str, str], ...] = (
        (
            "ty.toml",
            _replace_toml_section(
                (root / "ty.toml").read_text(encoding="utf-8"), "environment", TOML_PYVER_RE, pins.py_minor
            ),
        ),
        (
            "mise.toml",
            _replace_toml_section(
                (root / "mise.toml").read_text(encoding="utf-8"), "tools", TOML_PYPI_PY_RE, pins.py_minor
            ),
        ),
        ("dot/go.mod", GO_MOD_RE.sub(rf"\g<1>{pins.go_minor}\g<3>", (root / "dot/go.mod").read_text(encoding="utf-8"))),
        (
            "skills/go/references/foundation/templates/go.mod.template",
            GO_MOD_RE.sub(
                rf"\g<1>{pins.go_minor}\g<3>",
                (root / "skills/go/references/foundation/templates/go.mod.template").read_text(encoding="utf-8"),
            ),
        ),
        (
            "skills/go/references/foundation/templates/mise.toml",
            _replace_toml_section(
                (root / "skills/go/references/foundation/templates/mise.toml").read_text(encoding="utf-8"),
                "tools",
                TOML_GO_RE,
                pins.go_minor,
            ),
        ),
        (
            "skills/python/references/foundation/templates/mise.toml",
            _replace_toml_section(
                (root / "skills/python/references/foundation/templates/mise.toml").read_text(encoding="utf-8"),
                "tools",
                TOML_PY_RE,
                pins.py_minor,
            ),
        ),
        (
            "skills/docs/references/site/templates/mise.toml",
            _replace_toml_section(
                (root / "skills/docs/references/site/templates/mise.toml").read_text(encoding="utf-8"),
                "tools",
                TOML_PY_RE,
                pins.py_minor,
            ),
        ),
        (
            "skills/python/references/script/templates/script.py",
            PY_SCRIPT_RE.sub(
                rf"\g<1>{pins.py_minor}\g<3>",
                (root / "skills/python/references/script/templates/script.py").read_text(encoding="utf-8"),
            ),
        ),
    )
    for rel, updated in edits:
        _write_if_changed(root, rel, updated, (root / rel).read_text(encoding="utf-8"), changed)

    global_rel = "dot_config/mise/config.toml"
    g_orig = (root / global_rel).read_text(encoding="utf-8")
    g_next = _replace_toml_section(g_orig, "tools", TOML_GO_RE, pins.go_minor)
    g_next = _replace_toml_section(g_next, "tools", TOML_PY_RE, pins.py_minor)
    g_next = _replace_toml_section(g_next, "tools", TOML_PYPI_PY_RE, pins.py_minor)
    _write_if_changed(root, global_rel, g_next, g_orig, changed)

    df_py_orig = (root / DOCKERFILE_PY).read_text(encoding="utf-8")
    df_py_next = DF_PY_INSTALL_RE.sub(rf"\g<1>{pins.python}", df_py_orig)
    _write_if_changed(root, DOCKERFILE_PY, df_py_next, df_py_orig, changed)
    if (uv_m := DF_UV_DIGEST_RE.search(df_py_orig)) and uv_m.group(2) != pins.uv:
        reminders.append(
            f"{DOCKERFILE_PY}: ghcr.io/astral-sh/uv tag {uv_m.group(2)!r} != {pins.uv!r} (refresh tag and digest)"
        )
    df_go = (root / DOCKERFILE_GO).read_text(encoding="utf-8")
    if (go_m := DF_GO_DIGEST_RE.search(df_go)) and go_m.group(2) != pins.go_minor:
        reminders.append(f"{DOCKERFILE_GO}: golang tag {go_m.group(2)!r} != {pins.go_minor!r} (refresh tag and digest)")


def _resolve_bin(name: str) -> str:
    found = shutil.which(name)
    if not found:
        raise RuntimeError(f"{name} not found on PATH")
    return found


def _repo_mise_env(*, locked: bool) -> dict[str, str]:
    env = {k: v for k, v in os.environ.items() if k not in {"MISE_GLOBAL_CONFIG_FILE", "MISE_SYSTEM_CONFIG_FILE"}}
    global_cfg = env.get("MISE_CONFIG_DIR") or str(
        Path(env.get("XDG_CONFIG_HOME") or (Path.home() / ".config")) / "mise"
    )
    env["MISE_IGNORED_CONFIG_PATHS"] = global_cfg
    env["MISE_LOCKED"] = "1" if locked else "0"
    return env


def _refresh_locks_if_needed(root: Path, changed: list[str]) -> None:
    if "mise.toml" in changed:
        mise_bin = _resolve_bin("mise")
        subprocess.run([mise_bin, "lock", "--yes"], cwd=root, env=_repo_mise_env(locked=False), check=True)
        subprocess.run([mise_bin, "--locked", "install", "-y"], cwd=root, env=_repo_mise_env(locked=True), check=True)
    if "dot/go.mod" in changed:
        subprocess.run([_resolve_bin("go"), "-C", "dot", "mod", "tidy"], cwd=root, check=True)
    if "dot_config/mise/config.toml" in changed:
        subprocess.run(
            [_resolve_bin("mise"), "run", "_lock-global"], cwd=root, env=_repo_mise_env(locked=True), check=True
        )


def main() -> int:
    """Sync template pins from canonical repository pins."""
    root = Path.cwd()
    try:
        pins = _load_pins(root)
        changed: list[str] = []
        reminders: list[str] = []

        for rel in STARTER_MISE_FILES:
            orig = (root / rel).read_text(encoding="utf-8")
            updated = TOML_MIN_VER_RE.sub(rf"\g<1>{pins.mise}\g<3>", orig)
            _write_if_changed(root, rel, updated, orig, changed)

        for rel in _discover_workflows(root):
            orig = (root / rel).read_text(encoding="utf-8")
            updated = _sync_workflow_step(orig, "jdx/mise-action@", WF_MISE_VER_RE, pins.mise)
            if rel == CLOUD_RUN_DEPLOY:
                updated = _sync_workflow_step(
                    updated, "google-github-actions/setup-gcloud@", WF_GCLOUD_VER_RE, pins.gcloud
                )
                updated = _sync_workflow_step(
                    updated, "google-github-actions/deploy-cloudrun@", WF_DEPLOY_GCLOUD_RE, pins.gcloud
                )
            _write_if_changed(root, rel, updated, orig, changed)

        _sync_language_and_docker(root, pins, changed, reminders)

        root_dprint = (root / "dprint.jsonc").read_text(encoding="utf-8")
        tmpl_dprint = (root / DPRINT_TMPL).read_text(encoding="utf-8")
        if (want_block := DPRINT_PLUGINS_RE.search(root_dprint)) and DPRINT_PLUGINS_RE.search(tmpl_dprint):
            next_dprint = DPRINT_PLUGINS_RE.sub(lambda _: want_block.group(0), tmpl_dprint, count=1)
            _write_if_changed(root, DPRINT_TMPL, next_dprint, tmpl_dprint, changed)

        for msg in reminders:
            sys.stderr.write(f"reminder: {msg}\n")
        _refresh_locks_if_needed(root, changed)
        if changed:
            sys.stdout.write(f"Synced {len(changed)} template pin file(s).\n")
        else:
            sys.stdout.write("Template pins up to date.\n")
    except (OSError, subprocess.CalledProcessError, ValueError) as exc:
        sys.stderr.write(f"sync-pins: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
