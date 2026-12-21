from __future__ import annotations

import json
import os
import subprocess
import sys
from pathlib import Path
from typing import Any

import pytest
import yaml

from repo_helpers import ROOT


def _assert_ci_gate_steps(gate: dict[str, Any], workflow_permissions: dict[str, Any]) -> None:
    assert gate.get("permissions", workflow_permissions) == {"contents": "read"}
    commands = [step["run"] for step in gate["steps"] if "run" in step]
    assert "mise run all" in commands
    assert any("git status --porcelain" in command and "git status --short" in command for command in commands)
    checkout = next(step for step in gate["steps"] if step.get("uses", "").startswith("actions/checkout@"))
    assert "ref" not in checkout["with"]  # Checkout the triggering tag, never moving main.


def test_ci_template_supports_reusable_non_editable_release_gating() -> None:
    ci = yaml.safe_load((ROOT / "skills/github/references/ci-cd/templates/ci.yml").read_text(encoding="utf-8"))
    triggers = ci.get("on", ci.get(True, {}))
    assert "workflow_call" in triggers
    assert ci["env"]["MISE_LOCKED"] == "1"
    assert ci["env"]["UV_LOCKED"] == "1"
    assert ci["env"]["UV_NO_EDITABLE"] == "1"
    _assert_ci_gate_steps(ci["jobs"]["ci"], ci["permissions"])

    ci_go = yaml.safe_load((ROOT / "skills/github/references/ci-cd/templates/ci-go.yml").read_text(encoding="utf-8"))
    go_triggers = ci_go.get("on", ci_go.get(True, {}))
    assert "workflow_call" in go_triggers
    assert ci_go["env"]["GOTOOLCHAIN"] == "local"
    assert ci_go["env"]["MISE_LOCKED"] == "1"
    _assert_ci_gate_steps(ci_go["jobs"]["ci"], ci_go["permissions"])
    go_setup = next(
        step
        for step in ci_go["jobs"]["ci"]["steps"]
        if step.get("uses", "").startswith("fmind/.github/actions/setup-mise@")
    )
    assert go_setup["uses"].endswith("@e257518ba4387ec943f20986b819f7798d10d2fc")
    assert go_setup["with"]["version"] == "2026.12.12"
    go_commands = [step["run"] for step in ci_go["jobs"]["ci"]["steps"] if "run" in step]
    assert "go mod download" in go_commands
    assert any("mise run vuln" in cmd for cmd in go_commands)
    assert all("@latest" not in cmd for cmd in go_commands)


def test_go_security_and_goreleaser_templates_pin_and_attest() -> None:
    sec_go = yaml.safe_load(
        (ROOT / "skills/github/references/ci-cd/templates/security-go.yml").read_text(encoding="utf-8")
    )
    assert sec_go["env"]["GOTOOLCHAIN"] == "local"
    sec_setup = next(
        step
        for step in sec_go["jobs"]["scan"]["steps"]
        if step.get("uses", "").startswith("fmind/.github/actions/setup-mise@")
    )
    assert sec_setup["uses"].endswith("@e257518ba4387ec943f20986b819f7798d10d2fc")
    assert sec_setup["with"]["version"] == "2026.12.12"
    assert sec_setup["with"]["cache"] is False
    sec_commands = [step["run"] for step in sec_go["jobs"]["scan"]["steps"] if "run" in step]
    assert "mise run vuln" in sec_commands
    assert all("@latest" not in cmd for cmd in sec_commands)

    cd_go = yaml.safe_load(
        (ROOT / "skills/github/references/ci-cd/templates/cd-goreleaser.yml").read_text(encoding="utf-8")
    )
    assert cd_go["env"]["GOTOOLCHAIN"] == "local"
    release_job = cd_go["jobs"]["release"]
    cd_setup = next(
        step for step in release_job["steps"] if step.get("uses", "").startswith("fmind/.github/actions/setup-mise@")
    )
    assert cd_setup["uses"].endswith("@e257518ba4387ec943f20986b819f7798d10d2fc")
    assert cd_setup["with"]["version"] == "2026.12.12"
    assert cd_setup["with"]["tools"] == "go goreleaser"
    assert cd_setup["with"]["cache"] is False
    perms = release_job["permissions"]
    assert perms["attestations"] == "write"
    assert perms["artifact-metadata"] == "write"
    assert perms["id-token"] == "write"
    attest_step = next(step for step in release_job["steps"] if step.get("uses", "").startswith("actions/attest@"))
    assert attest_step["with"]["subject-checksums"] == "dist/checksums.txt"

    cd_lib = yaml.safe_load(
        (ROOT / "skills/github/references/ci-cd/templates/cd-go-lib.yml").read_text(encoding="utf-8")
    )
    assert cd_lib["env"]["GOTOOLCHAIN"] == "local"
    assert cd_lib["env"]["MISE_LOCKED"] == "1"
    lib_steps = cd_lib["jobs"]["release"]["steps"]
    lib_setup = next(step for step in lib_steps if step.get("uses", "").startswith("fmind/.github/actions/setup-mise@"))
    assert lib_setup["with"]["tools"] == "go"
    assert lib_setup["with"]["cache"] is False
    proxy_step = next(
        step
        for step in lib_steps
        if step.get("env", {}).get("GOPROXY") == "https://proxy.golang.org" and "go list -m" in step.get("run", "")
    )
    assert "TAG" in proxy_step["env"]


@pytest.mark.parametrize(
    "relative",
    [
        "skills/github/references/ci-cd/templates/cd-pypi.yml",
        "skills/github/references/ci-cd/templates/cd-go-lib.yml",
        "skills/github/references/ci-cd/templates/cd-goreleaser.yml",
        "skills/github/references/ci-cd/templates/cd-container.yml",
        "skills/github/references/ci-cd/templates/cd-pages.yml",
        "skills/gcloud/references/cloud-run/templates/deploy.yml",
    ],
)
def test_release_templates_gate_publishers_on_the_tagged_revision(relative: str) -> None:
    workflow = yaml.safe_load((ROOT / relative).read_text(encoding="utf-8"))
    jobs = workflow["jobs"]
    if "ci" in jobs:
        gate_name = "ci"
        gate = jobs[gate_name]
        assert gate["uses"] == "$/.github/workflows/ci.yml"
        assert gate.get("permissions", workflow["permissions"]) == {"contents": "read"}
    else:
        gate_name = "validate"
        _assert_ci_gate_steps(jobs[gate_name], workflow["permissions"])

    def _needs(job_name: str) -> list[str]:
        raw = jobs[job_name].get("needs", [])
        return [raw] if isinstance(raw, str) else list(raw)

    def _reaches_gate(job_name: str, seen: set[str] | None = None) -> bool:
        visited = set() if seen is None else seen
        if job_name in visited:
            return False
        visited.add(job_name)
        direct = _needs(job_name)
        return gate_name in direct or any(_reaches_gate(parent, visited) for parent in direct)

    for name, job in jobs.items():
        if name == gate_name:
            continue
        assert _reaches_gate(name), name
        assert "always(" not in job.get("if", "")
        assert not job.get("continue-on-error")


def test_container_release_promotes_only_after_digest_verification() -> None:
    path = ROOT / "skills/github/references/ci-cd/templates/cd-container.yml"
    steps = yaml.safe_load(path.read_text())["jobs"]["deploy-container"]["steps"]
    build = next(step for step in steps if step.get("uses", "").startswith("docker/build-push-action@"))
    assert build["with"]["tags"].endswith(":candidate-${{ github.sha }}")
    promotion = next(index for index, step in enumerate(steps) if step.get("name") == "Promote verified image")
    required = (
        "Scan every platform",
        "Verify image signature",
        "Verify platform attestations",
        "Attest build provenance",
    )
    for name in required:
        verified = next(index for index, step in enumerate(steps) if step.get("name") == name)
        assert verified < promotion
    assert all(not step.get("continue-on-error") and "if" not in step for step in steps)


@pytest.mark.parametrize(
    ("release_tag", "latest_tag", "expect_latest"),
    [
        ("v1.2.3", "v1.2.3", True),
        ("v1.2.3-rc.1", "v1.2.3", False),
        ("v1.1.0", "v1.2.3", False),
        ("v1.2.3\nINJECTED=value", "v1.2.3", False),
        ("v1/invalid", "v1.2.3", False),
        ("-invalid", "v1.2.3", False),
    ],
)
def test_registry_promotion_preserves_digest_and_rejects_invalid_tags(
    tmp_path: Path, release_tag: str, latest_tag: str, expect_latest: bool
) -> None:
    path = ROOT / "skills/github/references/ci-cd/templates/cd-container.yml"
    steps = yaml.safe_load(path.read_text())["jobs"]["deploy-container"]["steps"]
    promotion = next(step for step in steps if step.get("name") == "Promote verified image")
    executable = tmp_path / "docker"
    executable.write_text(
        f"#!{sys.executable} -IS\nimport json, os, sys\nfrom pathlib import Path\n"
        'Path(os.environ["CALLS"]).write_text(json.dumps(sys.argv[1:]))\n'
    )
    executable.chmod(0o755)
    calls = tmp_path / "calls.json"
    image = "ghcr.io/example/project@sha256:" + "a" * 64
    environment = {
        "PATH": f"{tmp_path}{os.pathsep}{os.defpath}",
        "CALLS": str(calls),
        "IMAGE": image,
        "IMAGE_REPOSITORY": "ghcr.io/example/project",
        "RELEASE_TAG": release_tag,
        "LATEST_TAG": latest_tag,
    }
    result = subprocess.run(
        ["bash", "-e", "-o", "pipefail", "-c", promotion["run"]],
        env=environment,
        text=True,
        capture_output=True,
        check=False,
        timeout=30,
    )
    if not release_tag.startswith("v1.") or "\n" in release_tag or "/" in release_tag:
        assert result.returncode != 0
        assert not calls.exists()
    else:
        assert result.returncode == 0, result.stderr
        expected_cmd = [
            "buildx",
            "imagetools",
            "create",
            "--prefer-index=false",
            "--tag",
            f"ghcr.io/example/project:{release_tag}",
        ]
        if expect_latest:
            expected_cmd += ["--tag", "ghcr.io/example/project:latest"]
        expected_cmd.append(image)
        assert json.loads(calls.read_text()) == expected_cmd


@pytest.mark.parametrize(
    "problem",
    [
        "none",
        "missing-arm64",
        "missing-platform",
        "unexpected-platform",
        "duplicate",
        "invalid-digest",
        "arm64-scan",
        "arm64-attestation",
        "older-release",
    ],
)
def test_every_platform_is_verified_before_index_promotion(tmp_path: Path, problem: str) -> None:
    """Run the shipped shell/Python steps against fake registry/signing boundaries."""
    workflow = yaml.safe_load((ROOT / "skills/github/references/ci-cd/templates/cd-container.yml").read_text())
    job = workflow["jobs"]["deploy-container"]
    amd64, arm64, index = ["sha256:" + character * 64 for character in "abc"]
    manifests = [
        {"platform": {"os": "linux", "architecture": arch}, "digest": digest}
        for arch, digest in (("amd64", amd64), ("arm64", arm64))
    ]
    if problem == "missing-arm64":
        manifests.pop()
    elif problem == "missing-platform":
        del manifests[1]["platform"]
    elif problem == "unexpected-platform":
        manifests[1]["platform"] = {"os": "linux", "architecture": "s390x"}
    elif problem == "duplicate":
        manifests.append(manifests[0])
    elif problem == "invalid-digest":
        manifests[1]["digest"] = "sha256:bad\nINJECTED=value"
    manifests.append(
        {
            "platform": {"os": "unknown", "architecture": "unknown"},
            "digest": index,
            "annotations": {"vnd.docker.reference.type": "attestation-manifest"},
        }
    )
    (tmp_path / "registry.json").write_text(json.dumps({"manifests": manifests}))
    executable = (
        f"#!{sys.executable} -IS\n"
        """import json, os, sys
from pathlib import Path
name, args = Path(sys.argv[0]).name, sys.argv[1:]
with Path(os.environ["CALLS"]).open("a") as stream:
    stream.write(json.dumps([name, *args]) + "\\n")
if name == "docker" and "inspect" in args:
    print(Path(os.environ["REGISTRY"]).read_text())
if name == "trivy" and "--format" not in args and args[-1].endswith(os.environ["ARM64"]) and os.environ["PROBLEM"] == "arm64-scan":
    sys.exit(1)
if name == "trivy" and "--output" in args:
    Path(args[args.index("--output") + 1]).write_text(json.dumps({"subject": args[-1]}))
if name == "cosign" and args[0] == "attest":
    assert json.loads(Path(args[args.index("--predicate") + 1]).read_text())["subject"] == args[-1]
if name == "cosign" and args[0] == "verify-attestation" and args[-1].endswith(os.environ["ARM64"]) and os.environ["PROBLEM"] == "arm64-attestation":
    sys.exit(1)
if name == "gh":
    print("refs/tags/v1.0.0")
    print("refs/tags/v1.2.3")
    if os.environ["PROBLEM"] == "older-release":
        print("refs/tags/v1.10.0")
    print("refs/tags/v2.0.0-rc.1")
"""
    )
    for name in ("docker", "trivy", "cosign", "gh"):
        path = tmp_path / name
        path.write_text(executable)
        path.chmod(0o755)
    github_output = tmp_path / "github_output"
    github_output.write_text("")
    environment = {
        "PATH": os.pathsep.join((str(tmp_path), str(Path(sys.executable).parent), os.defpath)),
        "RUNNER_TEMP": str(tmp_path),
        "GITHUB_OUTPUT": str(github_output),
        "GITHUB_REPOSITORY": "example/project",
        "GH_TOKEN": "fixture",
        "CALLS": str(tmp_path / "calls.jsonl"),
        "REGISTRY": str(tmp_path / "registry.json"),
        "PROBLEM": problem,
        "ARM64": arm64,
        "IMAGE": f"ghcr.io/example/project@{index}",
        "IMAGE_REPOSITORY": "ghcr.io/example/project",
        "PLATFORMS": job["env"]["PLATFORMS"],
        "IDENTITY": "fixture",
        "ISSUER": "fixture",
        "RELEASE_TAG": "v1.2.3",
    }
    steps = job["steps"]
    start = next(i for i, step in enumerate(steps) if step.get("name") == "Resolve platform digests")
    scripts = tmp_path / ".github/scripts"
    scripts.mkdir(parents=True)
    helper = ROOT / "skills/github/references/ci-cd/templates/image-platforms.py"
    (scripts / helper.name).write_bytes(helper.read_bytes())
    result: subprocess.CompletedProcess[str] | None = None
    for step in steps[start:]:
        if "run" not in step:
            continue
        result = subprocess.run(
            ["bash", "-e", "-o", "pipefail", "-c", step["run"]],
            cwd=tmp_path,
            env=environment,
            capture_output=True,
            text=True,
            timeout=30,
            check=False,
        )
        if result.returncode:
            break
        if step.get("id") == "latest":
            outputs = dict(line.split("=", 1) for line in github_output.read_text().splitlines() if "=" in line)
            environment["LATEST_TAG"] = outputs["tag"]
    assert result is not None
    expected_ok = problem in {"none", "older-release"}
    assert (result.returncode == 0) is expected_ok, result.stderr
    calls = [json.loads(line) for line in (tmp_path / "calls.jsonl").read_text().splitlines()]
    promoted = [call for call in calls if call[:4] == ["docker", "buildx", "imagetools", "create"]]
    assert bool(promoted) is expected_ok
    if problem == "arm64-scan":
        assert not any(call[0] == "cosign" for call in calls)
    if problem == "none":
        assert promoted[0][-1] == environment["IMAGE"]
        assert "ghcr.io/example/project:latest" in promoted[0]
    if problem == "older-release":
        assert environment["LATEST_TAG"] == "v1.10.0"
        assert "ghcr.io/example/project:v1.2.3" in promoted[0]
        assert "ghcr.io/example/project:latest" not in promoted[0]
        for prefix in (["trivy", "--config"], ["cosign", "attest"], ["cosign", "verify-attestation"]):
            assert {call[-1] for call in calls if call[:2] == prefix} == {
                f"ghcr.io/example/project@{amd64}",
                f"ghcr.io/example/project@{arm64}",
            }


def test_image_platforms_canonicalizes_arm64_v8_variant(tmp_path: Path) -> None:
    helper = ROOT / "skills/github/references/ci-cd/templates/image-platforms.py"
    amd64 = "sha256:" + "1" * 64
    arm64 = "sha256:" + "2" * 64
    index_path = tmp_path / "index.json"
    index_path.write_text(
        json.dumps(
            {
                "manifests": [
                    {"platform": {"os": "linux", "architecture": "amd64"}, "digest": amd64},
                    {"platform": {"os": "linux", "architecture": "arm64", "variant": "v8"}, "digest": arm64},
                ]
            }
        ),
        encoding="utf-8",
    )
    res = subprocess.run(
        [sys.executable, "-I", str(helper), str(index_path), "linux/amd64,linux/arm64"],
        capture_output=True,
        text=True,
        timeout=15,
        check=True,
    )
    assert res.stdout.splitlines() == [f"linux/amd64\t{amd64}", f"linux/arm64\t{arm64}"]
