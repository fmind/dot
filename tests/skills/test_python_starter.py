from __future__ import annotations

import json
import os
import re
import shlex
import subprocess
import sys
import tomllib
from pathlib import Path

import pytest

from repo_helpers import ROOT


def _render(name: str, replacements: dict[str, str], *, owner: str = "python", guide: str = "foundation") -> str:
    base = ROOT / "skills" / owner / ("references/" + guide if guide else "") / "templates"
    content = (base / name).read_text(encoding="utf-8")
    for placeholder, value in replacements.items():
        content = content.replace(placeholder, value)
    unresolved = {
        match.group()
        for match in re.finditer(r"<(?:owner|slug|package|description|holder|year|python_major_minor)>", content)
    }
    assert unresolved == set(), f"{name} retains placeholders: {sorted(unresolved)}"
    return content


def _write(root: Path, relative: str, content: str) -> None:
    path = root / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


_SHARED_CACHE_ENV: dict[str, str] = {}
_STARTER_TFLINT_ENV: dict[str, str] = {}


@pytest.fixture(scope="session", autouse=True)
def _starter_caches(tmp_path_factory: pytest.TempPathFactory) -> None:
    # Keep uv and dprint caches strictly per-worker under pytest's temp dir (uv's interpreter-v5
    # metadata writer can race on a cold shared cache under xdist) and isolated from real HOME.
    if token := os.environ.get("GITHUB_TOKEN"):
        _STARTER_TFLINT_ENV["GITHUB_TOKEN"] = token
    base = tmp_path_factory.getbasetemp()
    uv_env = os.environ.get("UV_CACHE_DIR")
    uv_cache = Path(uv_env).expanduser().resolve() if uv_env else (base / "uv-cache")
    dprint_cache = base / "dprint-cache"
    uv_cache.mkdir(parents=True, exist_ok=True)
    dprint_cache.mkdir(parents=True, exist_ok=True)
    _SHARED_CACHE_ENV.update({"UV_CACHE_DIR": str(uv_cache), "DPRINT_CACHE_DIR": str(dprint_cache)})


def _starter_env() -> dict[str, str]:
    environment: dict[str, str] = {
        **os.environ,
        **_SHARED_CACHE_ENV,
        "CI": "1",
        "NO_COLOR": "1",
        "UV_NO_PROGRESS": "1",
        "UV_PYTHON": sys.executable or "python",
        "UV_PYTHON_DOWNLOADS": "never",
    }
    # An inherited UV_PROJECT or UV_LOCKED would redirect or block uv; a generated project resolves itself.
    for key in ("UV_PROJECT", "UV_LOCKED", "UV_FROZEN", "VIRTUAL_ENV", "COVERAGE_FILE", "FORCE_COLOR", "PYTHON_COLORS"):
        environment.pop(key, None)
    return environment


def _mise_task_command(project: Path, task_name: str) -> tuple[list[str], dict[str, str]]:
    config = tomllib.loads((project / "mise.toml").read_text(encoding="utf-8"))
    task = config["tasks"][task_name]
    raw = task["run"]
    assert isinstance(raw, str)
    for key, value in config.get("vars", {}).items():
        raw = raw.replace(f"{{{{vars.{key}}}}}", str(value))
    env = {str(k): str(v) for k, v in task.get("env", {}).items()}
    return shlex.split(raw), env


def _run(
    root: Path,
    *command: str,
    expected_code: int = 0,
    extra_env: dict[str, str] | None = None,
    include_stderr: bool = False,
) -> str:
    env = _starter_env()
    if extra_env:
        env.update(extra_env)
    result = subprocess.run(
        list(command),
        cwd=str(root),
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        # Resolution and installs use the network; a stalled download must fail this test.
        timeout=600,
        check=False,
    )
    assert result.returncode == expected_code, f"{' '.join(command)} failed:\n{result.stdout}{result.stderr}"
    return f"{result.stdout}{result.stderr}" if include_stderr else result.stdout


def _materialize_shared_layer(
    project: Path, replacements: dict[str, str], *, license_template: str = "PROPRIETARY"
) -> None:
    _run(project, "git", "init", "-q", "-b", "main")
    _write(project, "src/starter_py/py.typed", "")
    _write(project, "README.md", "# Starter Python\n")
    _write(project, "CHANGELOG.md", "# Changelog\n\nAll notable changes to this project are documented in this file.\n")
    _write(
        project,
        "LICENSE",
        _render(license_template, replacements, owner="github", guide="project-license"),
    )
    _write(project, ".gitattributes", _render("gitattributes", replacements))
    _write(project, ".gitignore", _render("gitignore", replacements))
    _write(project, ".ignore", _render("ignore", replacements))
    _write(project, "AGENTS.md", _render("AGENTS.md.template", replacements))
    _write(project, "mise.toml", _render("mise.toml", replacements))
    _write(project, "lefthook.yml", _render("lefthook.yml", replacements))
    _write(project, "dprint.jsonc", _render("dprint.jsonc", replacements, owner="mise", guide=""))
    _write(project, ".betterleaks.toml", _render("betterleaks.toml", replacements, owner="code-security", guide=""))
    for wf in ("ci.yml", "security.yml"):
        _write(project, f".github/workflows/{wf}", _render(wf, replacements, owner="github", guide="ci-cd"))
    for gh_cfg in ("dependabot.yml", "arbitre.yaml"):
        _write(project, f".github/{gh_cfg}", _render(gh_cfg, replacements, owner="github", guide=""))


def _populate_starter_profile(project: Path, profile: str, replacements: dict[str, str]) -> None:
    if profile == "library":
        _write(project, "SECURITY.md", _render("SECURITY.md", replacements, owner="github", guide=""))
        docs_replacements = {
            **replacements,
            "<audience>": "engineers",
            "<achieve an outcome>": "ship verified packages",
            "<expected output>": "0.1.0",
        }
        zensical_cfg = _render("zensical.toml", docs_replacements, owner="docs", guide="site")
        for commented in (
            "# [project.plugins.mkdocstrings.handlers.python]",
            '# paths = ["src"]',
            "# [project.plugins.api-autonav]",
            '# modules = ["src/starter_py"]',
        ):
            zensical_cfg = zensical_cfg.replace(commented, commented.removeprefix("# "))
        _write(project, "zensical.toml", zensical_cfg)
        _write(project, "docs/index.md", _render("index.md", docs_replacements, owner="docs", guide="site"))
        _run(project, "uv", "add", "--dev", "zensical>=0.1.7,<0.2", "mkdocstrings-python")
        _write(project, "tests/test_library.py", _render("test_library.py.template", replacements))
        return
    if profile == "cli":
        _write(project, "src/starter_py/__init__.py", _render("init-cli.py", replacements, guide="argparse"))
        _write(project, "src/starter_py/__main__.py", _render("main.py.template", replacements, guide="argparse"))
        for name in ("test_smoke.py", "test_cli.py"):
            _write(project, f"tests/{name}", _render(f"{name}.template", replacements, guide="argparse"))
        return
    if profile == "web":
        deps = [
            "fastapi>=0.165.2",
            "granian[uvloop]",
            "sqlalchemy[postgresql-asyncpg]",
            "pydantic",
            "pydantic-settings",
            "starlette>=1.10",
            "structlog",
            "opentelemetry-api",
        ]
        dev_deps = [
            "granian[reload]",
            "httpx2>=2.18.1",
            "anyio",
            "testcontainers",
        ]
        _run(project, "uv", "add", *deps)
        _run(project, "uv", "add", "--dev", *dev_deps)
        _write(
            project,
            "src/starter_py/__init__.py",
            _render("init.py.template", replacements, owner="python", guide="fastapi"),
        )
        _write(project, "src/starter_py/telemetry.py", _render("telemetry.py", replacements))
        _write(project, "src/starter_py/__main__.py", _render("main.py.template", replacements, guide="argparse"))
        for dst, src in (
            ("test_web.py", "test_web.py.template"),
            ("test_integration.py", "test_integration.py.template"),
            ("conftest.py", "conftest.py"),
        ):
            _write(project, f"tests/{dst}", _render(src, replacements, owner="python", guide="fastapi"))
        _write(project, ".env.example", _render("env.example", replacements, owner="python", guide="fastapi"))
        _write(
            project,
            ".env",
            'DATABASE_URL=postgresql+asyncpg://env.invalid/db\nCORS_ORIGINS=["https://allowed.example"]\n',
        )
        return
    if profile == "mcp":
        _run(project, "uv", "add", "mcp>=2")
        _write(
            project,
            "src/starter_py/__init__.py",
            '"""Starter MCP package."""\n\nfrom starter_py.server import __version__, main, server\n\n__all__ = ["__version__", "main", "server"]\n',
        )
        _write(project, "src/starter_py/__main__.py", _render("main.py.template", replacements, guide="argparse"))
        _write(
            project,
            "src/starter_py/server.py",
            _render("server.py", replacements, owner="agent-frameworks", guide="mcp"),
        )
        _write(
            project,
            "tests/test_protocol.py",
            _render("test_protocol.py.template", replacements, owner="agent-frameworks", guide="mcp"),
        )
        return
    _run(
        project,
        "uv",
        "add",
        "polars",
        "pandera[polars]",
        "scikit-learn",
        "pydantic-settings[yaml]",
        "pydantic",
    )
    for mod in ("settings.py", "pipeline.py"):
        _write(project, f"src/starter_py/{mod}", _render(mod, replacements, owner="mlops", guide=""))
    _write(
        project, "tests/test_pipeline.py", _render("test_pipeline.py.template", replacements, owner="mlops", guide="")
    )


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
@pytest.mark.parametrize("profile", ["library", "cli", "web", "mcp", "ml"])
def test_python_starter_install_check_test_build_and_entrypoint(tmp_path: Path, profile: str) -> None:
    # HOME is tmp_path, so uv and Ruff caches must stay outside the generated project.
    project = tmp_path / "starter"
    project.mkdir()
    version = f"{sys.version_info.major}.{sys.version_info.minor}"
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-py",
        "<package>": "starter_py",
        "<description>": "Starter command line application",
        "<holder>": "Fixture Author",
        "<year>": "2026",
        "<python_major_minor>": version,
    }
    manifest = _render("pyproject.toml.template", replacements)
    parsed = tomllib.loads(manifest)
    assert parsed["project"]["dependencies"] == []
    assert parsed["project"]["license"] == "LicenseRef-Proprietary"
    assert parsed["project"]["authors"] == [{"name": "Fixture Author"}]
    assert "Security" not in parsed["project"]["urls"]
    assert "scripts" not in parsed["project"]
    if profile == "library":
        manifest = manifest.replace('license = "LicenseRef-Proprietary"', 'license = "MIT"')
        manifest = manifest.replace('# Security = "https://', 'Security = "https://')
        assert tomllib.loads(manifest)["project"]["urls"]["Security"] == (
            "https://github.com/example/starter-py/security/policy"
        )
    if profile in {"cli", "web", "mcp"}:
        manifest += '\n[project.scripts]\nstarter-py = "starter_py:main"\n'
    if profile == "web":
        manifest = manifest.replace(
            'filterwarnings = ["error"]\n',
            'filterwarnings = ["error"]\nmarkers = [\n  "integration: requires local Docker and disposable external services",\n]\n',
        )

    _write(project, "pyproject.toml", manifest)
    _write(project, ".python-version", f"{version}\n")
    _materialize_shared_layer(project, replacements, license_template="MIT" if profile == "library" else "PROPRIETARY")
    if profile == "web":
        mise_path = project / "mise.toml"
        mise_path.write_text(
            mise_path.read_text(encoding="utf-8").replace(
                'run = "{{vars.uv}} pytest"', "run = '{{vars.uv}} pytest -m \"not integration\"'"
            ),
            encoding="utf-8",
        )
    # Match bootstrap order: uv add builds the existing foundation before the profile replaces it.
    _write(project, "src/starter_py/__init__.py", _render("init-library.py", replacements))
    _populate_starter_profile(project, profile, replacements)

    _run(project, "uv", "lock")
    _run(project, "uv", "sync", "--locked")
    _run(project, "dprint", "fmt")
    _run(project, "dprint", "check")
    _run(project, "lefthook", "validate")
    _run(project, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
    _run(project, "typos", "--config", str(ROOT / "skills/docs/references/site/templates/typos.toml"))
    _run(project, "arbitre", "--strict-exit")
    _run(project, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
    # The documented gate formats materialized code for the selected Python target first.
    _run(project, "uv", "run", "--locked", "ruff", "format")
    _run(project, "uv", "run", "--locked", "ruff", "check")
    _run(project, "uv", "run", "--locked", "ruff", "format", "--check")
    _run(project, "uv", "run", "--locked", "ty", "check")
    # Exercise the exact starter mise.toml test task under CI's non-editable wheel mode.
    _run(project, "uv", "sync", "--all-groups", "--locked", extra_env={"UV_NO_EDITABLE": "1"})
    test_cmd, test_env = _mise_task_command(project, "test")
    _run(project, *test_cmd, extra_env={**test_env, "UV_NO_EDITABLE": "1"})
    _run(project, "uv", "build", "--clear", "--no-sources", "--out-dir", "dist")
    if profile == "library":
        _check_library_extras(project)
    _verify_installed_wheel(project, profile)


def _verify_installed_wheel(project: Path, profile: str) -> None:
    runtime = project / "runtime"
    _run(project, "uv", "venv", str(runtime))
    wheel = next((project / "dist").glob("*.whl"))
    requirements = _run(project, "uv", "export", "--locked", "--no-dev", "--no-emit-project")
    req_lines = [line for line in requirements.splitlines() if line and not line.startswith("#")]
    if req_lines:
        _write(project, "runtime-requirements.txt", requirements)
        _run(
            project,
            "uv",
            "pip",
            "sync",
            "--python",
            str(runtime / "bin/python"),
            "--require-hashes",
            "runtime-requirements.txt",
        )
    _run(project, "uv", "pip", "install", "--python", str(runtime / "bin/python"), "--no-deps", str(wheel))
    outside = project / "outside"
    outside.mkdir()
    assert (
        _run(outside, str(runtime / "bin/python"), "-c", "import starter_py; print(starter_py.__version__)")
        == "0.1.0\n"
    )
    if profile in {"web", "mcp"}:
        for command in ([str(runtime / "bin/starter-py")], [str(runtime / "bin/python"), "-m", "starter_py"]):
            assert _run(outside, *command, "--version") == "0.1.0\n"
            for flag in ("-h", "--help"):
                assert "starter-py" in _run(outside, *command, flag)
            _run(outside, *command, "--unknown-option", expected_code=2)
    if profile == "cli":
        for command in ([str(runtime / "bin/starter-py")], [str(runtime / "bin/python"), "-m", "starter_py"]):
            assert _run(outside, *command, "greet", "--name", "Ada") == "Hello, Ada!\n"
            assert _run(outside, *command, "--version") == "0.1.0\n"
            for flag in ("-h", "--help"):
                assert "greet" in _run(outside, *command, flag)
                assert "--name" in _run(outside, *command, "greet", flag)
            _run(outside, *command, "--unknown-option", expected_code=2)
            _run(outside, *command, expected_code=2)
        # The CLI profile ships on the standard library alone.
        assert req_lines == []


def _check_library_extras(project: Path) -> None:
    # Opt-in strict docs build renders every module's API page and fails on broken cross-references.
    _run(project, "uv", "run", "--locked", "zensical", "build", "--clean", "--strict")
    assert (project / "site/reference/starter_py/index.html").is_file()


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_pep723_script_starter_lock_audit_and_typecheck(tmp_path: Path) -> None:
    script = tmp_path / "script.py"
    script.write_text(
        (ROOT / "skills/python/references/script/templates/script.py").read_text(encoding="utf-8"),
        encoding="utf-8",
    )
    _run(tmp_path, "uv", "lock", "--script", str(script))
    assert (tmp_path / "script.py.lock").is_file()
    assert _run(tmp_path, "uv", "run", "--locked", "--script", str(script), "--version") == "0.1.0\n"
    _run(tmp_path, "uv", "audit", "--preview-features", "audit-command", "--locked", "--script", str(script))
    script_python = _run(tmp_path, "uv", "python", "find", "--script", str(script)).strip()
    ty_bin = str(ROOT / "tests/.venv/bin/ty")
    _run(tmp_path, ty_bin, "check", "--python", script_python, str(script))


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_standalone_zensical_docs_starter_builds_strictly(tmp_path: Path) -> None:
    site = tmp_path / "docs-starter"
    site.mkdir()
    _run(site, "git", "init", "-q", "-b", "main")
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-docs",
        "<package>": "starter-docs",
        "<description>": "Starter documentation site",
        "<holder>": "Fixture Author",
        "<year>": "2026",
        "<audience>": "engineers",
        "<achieve an outcome>": "ship verified documentation",
        "<expected output>": "0.1.0",
    }
    tpl_dir = ROOT / "skills/docs/references/site/templates"
    version = f"{sys.version_info.major}.{sys.version_info.minor}"
    _write(
        site,
        "pyproject.toml",
        f'[project]\nname = "starter-docs"\nversion = "0.1.0"\nrequires-python = ">={version}"\n'
        '[dependency-groups]\ndev = ["zensical>=0.1.7,<0.2"]\n',
    )
    _write(site, ".python-version", f"{version}\n")
    _write(site, "zensical.toml", _render("zensical.toml", replacements, owner="docs", guide="site"))
    _write(site, "docs/index.md", _render("index.md", replacements, owner="docs", guide="site"))
    _write(site, "docs/guides/lesson.md", (tpl_dir / "lesson.md").read_text(encoding="utf-8"))
    _write(site, "includes/abbreviations.md", (tpl_dir / "abbreviations.md").read_text(encoding="utf-8"))
    _write(site, "docs/stylesheets/fmind.css", ":root { --md-primary-fg-color: #174ea6; }\n")
    _write(site, ".gitignore", "site/\n.cache/\n.venv/\n")
    _write(site, "CHANGELOG.md", "# Changelog\n\nAll notable changes to this project are documented in this file.\n")
    _write(site, "mise.toml", (tpl_dir / "mise.toml").read_text(encoding="utf-8"))
    _write(site, "lefthook.yml", (tpl_dir / "lefthook.yml").read_text(encoding="utf-8"))
    _write(site, "dprint.jsonc", (ROOT / "skills/mise/templates/dprint.jsonc").read_text(encoding="utf-8"))
    _write(site, ".typos.toml", (tpl_dir / "typos.toml").read_text(encoding="utf-8"))
    _write(site, ".betterleaks.toml", _render("betterleaks.toml", replacements, owner="code-security", guide=""))
    _write(
        site,
        ".github/arbitre.yaml",
        (ROOT / "skills/github/templates/arbitre.yaml").read_text(encoding="utf-8"),
    )
    dependabot_text = (ROOT / "skills/github/templates/dependabot.yml").read_text(encoding="utf-8")
    _write(site, ".github/dependabot.yml", dependabot_text.split("\n  - package-ecosystem: uv\n", 1)[0] + "\n")
    _write(site, ".github/workflows/docs.yml", (tpl_dir / "docs.yml").read_text(encoding="utf-8"))

    _run(site, "uv", "lock")
    _run(site, "uv", "sync", "--locked")
    _run(site, "uv", "run", "--locked", "zensical", "build", "--clean", "--strict")
    assert (site / "site/index.html").is_file()
    assert (site / "site/llms.txt").is_file()
    # Ignored build artifacts under site/ must never pollute offline checks.
    _run(site, "dprint", "check")
    _run(site, "lefthook", "validate")
    _run(site, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
    _run(site, "typos")
    _run(site, "arbitre", "--strict-exit")
    _run(site, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_opentofu_starter_validates(tmp_path: Path) -> None:
    iac = tmp_path / "iac"
    iac.mkdir()
    _run(iac, "git", "init", "-q", "-b", "main")
    replacements = {
        "<slug>": "demo-svc",
        "<project>": "demo-proj-123",
        "<region>": "europe-west1",
        "<holder>": "Fixture Author",
        "<year>": "2026",
    }
    iac_tpl = ROOT / "skills/infra/references/opentofu/templates"
    file_map = {
        "README.md": "README.md",
        "tofu.yml": ".github/workflows/tofu.yml",
        "versions.tf": "versions.tf",
        "main.tf": "main.tf",
        "variables.tf": "variables.tf",
        "outputs.tf": "outputs.tf",
        "terraform.example.tfvars": "terraform.example.tfvars",
        "main.tftest.hcl": "tests/main.tftest.hcl",
        "tflint.hcl": ".tflint.hcl",
        "terraform-docs.yml": ".terraform-docs.yml",
        "gitignore": ".gitignore",
        "lefthook.yml": "lefthook.yml",
        "mise.toml": "mise.toml",
    }
    for src_name, dst_rel in file_map.items():
        text = (iac_tpl / src_name).read_text(encoding="utf-8")
        for placeholder, value in replacements.items():
            text = text.replace(placeholder, value)
        _write(iac, dst_rel, text)
    _write(iac, "LICENSE", _render("PROPRIETARY", replacements, owner="github", guide="project-license"))
    _write(iac, "CHANGELOG.md", "# Changelog\n\nAll notable changes to this project are documented in this file.\n")
    _write(iac, "trivy.yaml", (ROOT / "skills/code-security/references/trivy/templates/trivy.yaml").read_text())
    _write(iac, "dprint.jsonc", (ROOT / "skills/mise/templates/dprint.jsonc").read_text())
    _write(iac, ".betterleaks.toml", _render("betterleaks.toml", replacements, owner="code-security", guide=""))
    _write(
        iac,
        ".github/arbitre.yaml",
        (ROOT / "skills/github/templates/arbitre.yaml").read_text(encoding="utf-8"),
    )
    dependabot_text = (ROOT / "skills/github/templates/dependabot.yml").read_text(encoding="utf-8")
    _write(iac, ".github/dependabot.yml", dependabot_text.split("\n  - package-ecosystem: uv\n", 1)[0] + "\n")

    _run(iac, "tofu", "fmt", "-check", "-recursive")
    _run(iac, "arbitre", "--strict-exit")
    _run(iac, "terraform-docs", ".")
    _run(iac, "dprint", "fmt", "README.md")
    _run(iac, "dprint", "check")
    _run(iac, "lefthook", "validate")
    _run(iac, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
    _run(iac, "typos", "--config", str(ROOT / "skills/docs/references/site/templates/typos.toml"))
    _run(
        iac,
        "trivy",
        "--config",
        "trivy.yaml",
        "config",
        "--tf-vars",
        "terraform.example.tfvars",
        ".",
    )
    _run(iac, "tofu", "init", "-backend=false", "-input=false")
    _run(iac, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
    _run(iac, "tofu", "validate")
    # Pass runner GITHUB_TOKEN narrowly to tflint --init (isolated_terminal strips it globally) to avoid GitHub API 403s.
    tflint_config = f"--config={iac / '.tflint.hcl'}"
    _run(iac, "tflint", tflint_config, "--init", extra_env=_STARTER_TFLINT_ENV or None)
    _run(iac, "tflint", tflint_config, "--recursive")
    _run(iac, "tofu", "test")


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_python_acceptance_starter_validates(tmp_path: Path) -> None:
    project = tmp_path / "acceptance-starter"
    project.mkdir()
    version = f"{sys.version_info.major}.{sys.version_info.minor}"
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-py",
        "<package>": "starter_py",
        "<description>": "Starter acceptance application",
        "<holder>": "Fixture Author",
        "<year>": "2026",
        "<python_major_minor>": version,
    }
    manifest = _render("pyproject.toml.template", replacements)
    _write(project, "pyproject.toml", manifest)
    _write(project, ".python-version", f"{version}\n")
    _materialize_shared_layer(project, replacements)
    _write(
        project,
        "src/starter_py/__init__.py",
        _render("init-library.py", replacements)
        + '\n\ndef greet(name: str) -> str:\n    """Return a greeting for one customer name."""\n    return f"Hello, {name}!"\n',
    )

    _write(
        project,
        "tests/claims/test_orders.py",
        '"""Customer Greetings\n'
        "\n"
        "Public greeting contracts.\n"
        '"""\n'
        "\n"
        "import pytest\n"
        "from pytest_claims import claim, masked, record, step\n"
        "\n"
        "from starter_py import greet\n"
        "\n"
        "\n"
        "class TestPersonalizedGreeting:\n"
        '    """Personalized Greeting\n'
        "\n"
        "    Deterministic greeting responses.\n"
        '    """\n'
        "\n"
        '    @claim(id="GREET-NAMED", tags=("api",))\n'
        "    @pytest.mark.parametrize(\n"
        '        ("customer", "expected"),\n'
        '        [("Ada", "Hello, Ada!"), ("Grace", "Hello, Grace!")],\n'
        '        ids=["ada", "grace"],\n'
        "    )\n"
        "    def test_greet_customer(self, customer: str, expected: str) -> None:\n"
        '        """Greets a named customer cleanly."""\n'
        '        with step("Call `greet()` through the public API"):\n'
        "            actual = greet(customer)\n"
        '            record(customer=customer, output=actual, session_token=masked("synth-tok-1234"))\n'
        "            assert actual == expected\n",
    )
    _write(
        project,
        "tests/test_unit.py",
        'from starter_py import greet\n\n\ndef test_greet_unit() -> None:\n    assert greet("Ada") == "Hello, Ada!"\n',
    )
    _run(project, "git", "config", "user.name", "Fixture Author")
    _run(project, "git", "config", "user.email", "fixture@example.invalid")
    _run(project, "git", "remote", "add", "origin", "https://github.com/example/starter-py.git")
    _run(project, "git", "add", ".")
    _run(project, "git", "commit", "-q", "-m", "initial")

    _run(project, "uv", "lock")
    _run(project, "uv", "sync", "--locked")
    _run(project, "uv", "run", "--locked", "ruff", "check")
    _run(project, "uv", "run", "--locked", "ruff", "format", "--check")
    _run(project, "uv", "run", "--locked", "ty", "check")
    unit_out = _run(
        project,
        "uv",
        "run",
        "--locked",
        "pytest",
        "-q",
        "-m",
        "not claims",
    )
    assert "1 passed" in unit_out
    claims_cmd, claims_env = _mise_task_command(project, "claims")
    claims_out = _run(project, *claims_cmd, extra_env=claims_env)
    assert "2 passed" in claims_out
    assert "wrote 1 module(s)" in claims_out

    orders_md = (project / "claims/orders.md").read_text(encoding="utf-8")
    assert "GREET-NAMED: Greets a named customer cleanly" in orders_md
    assert "Call `greet()` through the public API" in orders_md
    assert "synth-tok-1234" not in orders_md

    orders_json = json.loads((project / "claims/json/orders.json").read_text(encoding="utf-8"))
    assert orders_json["schema_version"] == 1
    assert orders_json["counts"]["implemented"] == 1

    test_cmd, test_env = _mise_task_command(project, "test")
    check_out = _run(project, *test_cmd, "--claims-check", extra_env=test_env)
    assert "verified 1 module(s)" in check_out

    # Confirm native claims_forbid_fixtures mechanically blocks internal monkeypatching at collection.
    bad_test = project / "tests/claims/test_bad_mock.py"
    bad_test.write_text(
        '"""Bad Mock"""\n\nfrom pytest_claims import claim\n\n\n'
        '@claim(id="BAD-MOCK")\ndef test_uses_monkeypatch(monkeypatch) -> None:\n'
        '    """Must reject monkeypatch."""\n    assert monkeypatch is not None\n',
        encoding="utf-8",
    )
    try:
        bad_out = _run(
            project,
            "uv",
            "run",
            "--locked",
            "pytest",
            "-q",
            str(bad_test),
            expected_code=4,
            include_stderr=True,
        )
        assert "uses forbidden fixture(s): monkeypatch" in bad_out
    finally:
        bad_test.unlink()

    _run(project, "dprint", "check")
    _run(
        project,
        "betterleaks",
        "fs",
        ".",
        "--config",
        ".betterleaks.toml",
        "--redact=100",
        "--no-banner",
    )
