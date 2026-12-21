"""Materialize and verify Go starter templates and GoReleaser snapshot builds."""

from __future__ import annotations

import json
import os
import re
import subprocess
import tarfile
from pathlib import Path

import pytest

from repo_helpers import ROOT

_SHARED_ENV: dict[str, str] = {}


def _render(relative: str, replacements: dict[str, str]) -> str:
    content = (ROOT / relative).read_text(encoding="utf-8")
    for placeholder, value in replacements.items():
        content = content.replace(placeholder, value)
    unresolved = {
        match.group() for match in re.finditer(r"<(?:owner|slug|package|import_path|description|holder|year)>", content)
    }
    assert unresolved == set(), f"{relative} retains placeholders: {sorted(unresolved)}"
    return content


def _write(root: Path, relative: str, content: str) -> None:
    path = root / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


@pytest.fixture(scope="session", autouse=True)
def _go_caches(tmp_path_factory: pytest.TempPathFactory) -> None:
    # Share Go's concurrency-safe module/build caches across xdist workers while isolating dprint cache.
    base = tmp_path_factory.getbasetemp()
    dprint_cache = base / "dprint-cache"
    gci_cache = base / "golangci-lint-cache"
    dprint_cache.mkdir(parents=True, exist_ok=True)
    gci_cache.mkdir(parents=True, exist_ok=True)
    gomodcache = os.environ.get("GOMODCACHE") or subprocess.check_output(["go", "env", "GOMODCACHE"], text=True).strip()
    gocache = os.environ.get("GOCACHE") or subprocess.check_output(["go", "env", "GOCACHE"], text=True).strip()
    _SHARED_ENV.update(
        {
            "DPRINT_CACHE_DIR": str(dprint_cache),
            "GOLANGCI_LINT_CACHE": str(gci_cache),
            "GOMODCACHE": gomodcache,
            "GOCACHE": gocache,
        }
    )


def _go_env() -> dict[str, str]:
    return {**os.environ, **_SHARED_ENV, "CI": "1", "NO_COLOR": "1", "TZ": "UTC"}


def _run(root: Path, *command: str, expected_code: int = 0, extra_env: dict[str, str] | None = None) -> str:
    env = _go_env()
    if extra_env:
        env.update(extra_env)
    result = subprocess.run(
        list(command),
        cwd=str(root),
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=600,
        check=False,
    )
    if expected_code == 0:
        assert result.returncode == 0, f"{' '.join(command)} failed:\n{result.stdout}{result.stderr}"
    else:
        assert result.returncode == expected_code, f"{' '.join(command)} exit={result.returncode}\n{result.stderr}"
    return result.stdout


def _materialize_shared(project: Path, replacements: dict[str, str]) -> None:
    _run(project, "git", "init", "-q", "-b", "main")
    _write(project, "README.md", "# Starter Go\n")
    _write(project, "LICENSE", _render("skills/github/references/project-license/templates/MIT", replacements))
    _write(project, ".gitattributes", _render("skills/go/references/foundation/templates/gitattributes", replacements))
    _write(project, ".gitignore", _render("skills/go/references/foundation/templates/gitignore", replacements))
    _write(project, ".ignore", _render("skills/go/references/foundation/templates/ignore", replacements))
    _write(project, "AGENTS.md", _render("skills/go/references/foundation/templates/AGENTS.md.template", replacements))
    _write(project, "mise.toml", _render("skills/go/references/foundation/templates/mise.toml", replacements))
    _write(project, "lefthook.yml", _render("skills/go/references/foundation/templates/lefthook.yml", replacements))
    _write(project, ".golangci.yml", _render("skills/go/references/foundation/templates/golangci.yml", replacements))
    _write(project, "dprint.jsonc", _render("skills/mise/templates/dprint.jsonc", replacements))
    _write(
        project,
        ".betterleaks.toml",
        _render("skills/go/references/foundation/templates/betterleaks.toml", replacements),
    )
    _write(
        project,
        ".github/workflows/ci.yml",
        _render("skills/github/references/ci-cd/templates/ci-go.yml", replacements),
    )
    _write(
        project,
        ".github/workflows/security.yml",
        _render("skills/github/references/ci-cd/templates/security-go.yml", replacements),
    )
    _write(project, ".github/arbitre.yaml", _render("skills/github/templates/arbitre.yaml", replacements))
    _write(project, ".github/dependabot.yml", _render("skills/github/templates/dependabot-go.yml", replacements))
    _write(project, "go.mod", _render("skills/go/references/foundation/templates/go.mod.template", replacements))
    _write(
        project,
        "startergo.go",
        _render("skills/go/references/foundation/templates/lib.go.template", replacements),
    )
    _write(
        project,
        "startergo_test.go",
        _render("skills/go/references/foundation/templates/lib_test.go.template", replacements),
    )


def _populate_profile(project: Path, profile: str, replacements: dict[str, str]) -> None:
    if profile == "library":
        return
    if profile == "cli":
        _write(
            project,
            "cmd/starter-go/main.go",
            _render("skills/go/references/cli/templates/main.go.template", replacements),
        )
        _write(
            project,
            "cmd/starter-go/main_test.go",
            _render("skills/go/references/cli/templates/main_test.go.template", replacements),
        )
        return
    if profile == "web":
        _write(
            project,
            "cmd/starter-go/main.go",
            _render("skills/go/references/http-api/templates/main.go.template", replacements),
        )
        _write(
            project,
            "server.go",
            _render("skills/go/references/http-api/templates/server.go.template", replacements),
        )
        _write(
            project,
            "server_test.go",
            _render("skills/go/references/http-api/templates/server_test.go.template", replacements),
        )
        _write(
            project,
            "telemetry.go",
            _render("skills/go/references/foundation/templates/telemetry.go.template", replacements),
        )
        _write(
            project,
            ".env.example",
            _render("skills/go/references/http-api/templates/env.example", replacements),
        )
        return
    if profile == "web-ui":
        _write(
            project,
            "templates/layout.templ",
            _render("skills/go/references/web-ui/templates/layout.templ.template", replacements),
        )
        _write(
            project,
            "templates/home.templ",
            _render("skills/go/references/web-ui/templates/home.templ.template", replacements),
        )
        _write(project, "assets/styles.css", _render("skills/go/references/web-ui/templates/styles.css", replacements))
        _write(project, "static/app.css", "body { margin: 0; }\n")
        _write(project, ".air.toml", _render("skills/go/references/web-ui/templates/air.toml", replacements))
        _write(
            project,
            "server.go",
            _render("skills/go/references/web-ui/templates/server.go.template", replacements),
        )
        _write(
            project,
            "server_test.go",
            _render("skills/go/references/web-ui/templates/server_test.go.template", replacements),
        )
        _run(project, "go", "get", "github.com/a-h/templ@latest")
        _run(project, "go", "get", "-tool", "github.com/a-h/templ/cmd/templ@latest")
        _run(project, "go", "tool", "templ", "generate")
        return
    if profile == "mcp":
        _write(
            project,
            "cmd/starter-go/main.go",
            _render("skills/agent-frameworks/references/mcp/templates/server.go.template", replacements),
        )
        _write(
            project,
            "cmd/starter-go/server_test.go",
            _render("skills/agent-frameworks/references/mcp/templates/test_protocol.go.template", replacements),
        )
        return
    _write(
        project,
        "cmd/starter-go/main.go",
        _render("skills/agent-frameworks/templates/adk_go_main.go.template", replacements),
    )


def _smoke_binary(project: Path, profile: str) -> None:
    if profile not in {"cli", "web", "mcp"}:
        return
    binary = project / "bin/starter-go"
    _run(project, "go", "build", "-o", str(binary), "./cmd/starter-go", extra_env={"CGO_ENABLED": "0"})
    assert "0.1.0" in _run(project, str(binary), "--version")
    assert "starter-go" in _run(project, str(binary), "--help")
    _run(project, str(binary), "--unknown-flag", expected_code=2)
    if profile == "cli":
        _run(project, str(binary), "unknown-subcommand", expected_code=2)
        _run(project, str(binary), "greet", "--unknown-flag", expected_code=2)
        assert _run(project, str(binary), "greet", extra_env={"GREET_NAME": "Ada"}) == "Hello, Ada!\n"
        assert json.loads(_run(project, str(binary), "greet", "--json", extra_env={"GREET_NAME": "Ada"})) == {
            "message": "Hello, Ada!"
        }
        assert "complete" in _run(project, str(binary), "completion", "fish")


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
@pytest.mark.parametrize("profile", ["library", "cli", "web", "web-ui", "mcp", "adk"])
def test_go_starter_install_check_test_build_and_entrypoint(tmp_path: Path, profile: str) -> None:
    project = tmp_path / "starter-go"
    project.mkdir()
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-go",
        "<package>": "startergo",
        "<import_path>": "github.com/example/starter-go",
        "<description>": "Starter Go application",
        "<holder>": "Fixture Author",
        "<year>": "2026",
    }
    _materialize_shared(project, replacements)
    _populate_profile(project, profile, replacements)

    _run(project, "go", "mod", "tidy")
    _run(project, "dprint", "fmt")
    _run(project, "dprint", "check")
    _run(project, "lefthook", "validate")
    _run(project, "lychee", "--offline", "--include-fragments", "--no-progress", "--extensions", "md", ".")
    _run(project, "typos", "--config", str(ROOT / "skills/docs/references/site/templates/typos.toml"))
    _run(project, "arbitre", "--strict-exit")
    _run(project, "betterleaks", "fs", ".", "--config", ".betterleaks.toml", "--redact=100", "--no-banner")
    _run(project, "golangci-lint", "config", "verify")
    _run(project, "golangci-lint", "fmt")
    _run(project, "golangci-lint", "fmt", "--diff")
    _run(project, "golangci-lint", "run", "./...")
    _run(project, "go", "mod", "tidy", "-diff")
    _run(project, "go", "mod", "verify")
    _run(
        project,
        "gotestsum",
        "--format",
        "pkgname",
        "--format-hide-empty-pkg",
        "--",
        "-race",
        "-count=1",
        "-shuffle=on",
        "./...",
    )
    _run(project, "go", "build", "-trimpath", "./...", extra_env={"CGO_ENABLED": "0"})
    _smoke_binary(project, profile)


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_go_releaser_starter_validates_and_snapshots(tmp_path: Path) -> None:
    project = tmp_path / "release-go"
    project.mkdir()
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-go",
        "<package>": "startergo",
        "<import_path>": "github.com/example/starter-go",
        "<description>": "Starter Go CLI release",
        "<holder>": "Fixture Author",
        "<year>": "2026",
    }
    _materialize_shared(project, replacements)
    _populate_profile(project, "cli", replacements)
    _write(
        project,
        ".goreleaser.yaml",
        _render("skills/go/references/release/templates/goreleaser.yaml", replacements),
    )
    _run(project, "go", "mod", "tidy")
    _run(project, "git", "config", "user.name", "Fixture Author")
    _run(project, "git", "config", "user.email", "fixture@example.invalid")
    _run(project, "git", "remote", "add", "origin", "https://github.com/example/starter-go.git")
    _run(project, "git", "add", ".")
    _run(project, "git", "commit", "-q", "-m", "initial")

    _run(project, "goreleaser", "check")
    _run(project, "goreleaser", "release", "--snapshot", "--clean")
    archives = sorted((project / "dist").glob("*.tar.gz"))
    assert len(archives) == 4, archives
    with tarfile.open(archives[0], "r:gz") as tf:
        assert any(Path(name).name == "starter-go" for name in tf.getnames()), tf.getnames()
    assert (project / "dist/checksums.txt").is_file()


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_go_claims_starter_generates_and_checks(tmp_path: Path) -> None:
    project = tmp_path / "claims-go"
    project.mkdir()
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-go",
        "<package>": "startergo",
        "<import_path>": "github.com/example/starter-go",
        "<description>": "Starter Go library with go-claims",
        "<holder>": "Fixture Author",
        "<year>": "2026",
    }
    _materialize_shared(project, replacements)
    synthetic_secret = "synth-starter-token-7419"
    _write(
        project,
        "claim_starter_test.go",
        f"""package startergo_test

import (
\t"testing"

\t"github.com/fmind/go-claims"

\t"github.com/example/starter-go"
)

var modStarter = claims.Module{{
\tSlug:        "starter",
\tTitle:       "Starter",
\tDescription: "Greeting contract for the Go starter.",
}}

func TestStarterGreet(t *testing.T) {{
\tt.Parallel()

\tmodStarter.Test(t, claims.Spec{{
\t\tID:    "START-GREET",
\t\tTitle: "Greet returns a formatted greeting",
\t}}, func(c *claims.C) {{
\t\tc.Step("Greet Ada and mask synthetic token", func() {{
\t\t\tgot, err := startergo.Greet("Ada")
\t\t\tif err != nil {{
\t\t\t\tc.Fatalf("unexpected error: %v", err)
\t\t\t}}
\t\t\tif got != "Hello, Ada!" {{
\t\t\t\tc.Fatalf("got %q, want %q", got, "Hello, Ada!")
\t\t\t}}
\t\t\tc.Record("greeting", got)
\t\t\tc.Record("token", claims.Mask("{synthetic_secret}"))
\t\t}})
\t}})
}}
""",
    )
    proxy_env = {"GOPROXY": "https://proxy.golang.org"}
    _run(project, "go", "get", "github.com/fmind/go-claims@v0.2.0", extra_env=proxy_env)
    _run(project, "go", "get", "-tool", "github.com/fmind/go-claims/cmd/go-claims@v0.2.0", extra_env=proxy_env)
    _run(project, "go", "mod", "tidy", extra_env=proxy_env)
    _run(project, "go", "tool", "go-claims", "generate", "-race", "./...")
    _run(
        project,
        "gotestsum",
        "--format",
        "pkgname",
        "--format-hide-empty-pkg",
        "--raw-command",
        "--",
        "go",
        "tool",
        "go-claims",
        "check",
        "-test-json",
        "-race",
        "./...",
        "--",
        "-shuffle=on",
    )
    preview = _run(project, "go", "tool", "go-claims", "preview", "-run", "TestStarterGreet", "./...")
    assert "START-GREET" in preview
    for rel in ("claims/README.md", "claims/starter.md", "claims/json/index.json", "claims/json/starter.json"):
        path = project / rel
        assert path.is_file(), f"missing {rel}"
        content = path.read_text(encoding="utf-8")
        assert synthetic_secret not in content, f"{rel} leaked masked secret"
        if rel.endswith(".md"):
            assert "<!-- Generated by go-claims. Do not edit. -->" in content, f"{rel} missing marker"


@pytest.mark.skipif(os.environ.get("DOT_STARTER_SMOKE") != "1", reason="run with mise run test:starters")
def test_go_dockerfile_starter_passes_trivy_config(tmp_path: Path) -> None:
    dockerfile = tmp_path / "Dockerfile"
    dockerfile.write_text(
        _render("skills/infra/references/containerize/templates/Dockerfile.go", {"<slug>": "starter-go"}),
        encoding="utf-8",
    )
    _run(
        tmp_path,
        "trivy",
        "--quiet",
        "--config",
        str(ROOT / "skills/code-security/references/trivy/templates/trivy.yaml"),
        "config",
        "--severity",
        "MEDIUM,HIGH,CRITICAL",
        str(dockerfile),
    )
