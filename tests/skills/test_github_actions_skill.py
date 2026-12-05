from __future__ import annotations

import ast
import json
import os
import re
import subprocess
import sys
from collections.abc import Iterator
from pathlib import Path

import pytest
import yaml

from repo_helpers import ACTIONS, ROOT, WORKFLOWS

ACTION = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}$")
COMMENTED_ACTION = re.compile(
    r"^\s*(?:-\s*)?uses:\s+[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}\s+#\s+v\d[^\s]*\s*$"
)


def _walk(value: object) -> Iterator[object]:
    if isinstance(value, dict):
        for key, child in value.items():
            if key == "uses":
                yield child
            yield from _walk(child)
    elif isinstance(value, list):
        for child in value:
            yield from _walk(child)


def test_workflow_actions_are_immutable_and_version_commented() -> None:
    lock_path = ROOT / ".github/workflows/actions.lock"
    lock_deps: dict[str, object] = {}
    lock_workflows: dict[str, list[str]] = {}
    if lock_path.is_file():
        loaded = yaml.safe_load(lock_path.read_text(encoding="utf-8"))
        lock_deps = loaded.get("dependencies", {}) if isinstance(loaded, dict) else {}
        lock_workflows = loaded.get("workflows", {}) if isinstance(loaded, dict) else {}
        assert lock_deps, "actions.lock must declare locked dependencies"
        for key, entry in lock_deps.items():
            assert isinstance(entry, dict), key
            commit = entry.get("commit")
            assert isinstance(commit, str), (key, commit)
            assert re.fullmatch(r"sha1-[0-9a-f]{40}", commit), (key, commit)
            assert isinstance(entry.get("owner_id"), int), (key, entry)
            assert isinstance(entry.get("repo_id"), int), (key, entry)

    for path in (*WORKFLOWS, *ACTIONS):
        content = path.read_text(encoding="utf-8")
        workflow = yaml.safe_load(content)
        uses = [value for value in _walk(workflow) if isinstance(value, str) and not value.startswith(("./", "$/"))]

        assert uses, path
        if lock_deps and path.parent == ROOT / ".github/workflows":
            rel = path.relative_to(ROOT).as_posix()
            assert rel in lock_workflows, f"{rel} missing from actions.lock workflows"
            missing = []
            for value in uses:
                repo_path, ref = value.rsplit("@", 1)
                repo_key = f"{'/'.join(repo_path.split('/')[:2])}@{ref}"
                if value not in lock_deps and repo_key not in lock_deps:
                    missing.append(value)
            assert not missing, f"{path}: unlocked uses entries: {missing}"
            continue
        assert all(ACTION.fullmatch(value) for value in uses), path
        action_lines = [
            line
            for line in content.splitlines()
            if re.match(r"^\s*(?:-\s*)?uses:", line) and not re.match(r"^\s*(?:-\s*)?uses:\s+(?:\./|\$/)", line)
        ]
        assert all(COMMENTED_ACTION.fullmatch(line) for line in action_lines), path


def _dependabot_dir_matches(pattern: str, target_dir: str) -> bool:
    norm_pat = pattern.rstrip("/") or "/"
    norm_dir = target_dir.rstrip("/") or "/"
    if norm_pat == norm_dir:
        return True
    if norm_pat.endswith("/**/*"):
        prefix = norm_pat.removesuffix("/**/*")
        return norm_dir == prefix or norm_dir.startswith(f"{prefix}/")
    if norm_pat.endswith("/*"):
        prefix = norm_pat.removesuffix("/*")
        return norm_dir.startswith(f"{prefix}/") and "/" not in norm_dir.removeprefix(f"{prefix}/")
    return False


def test_dependabot_covers_local_composite_actions() -> None:
    local_actions = list((ROOT / ".github/actions").rglob("action.y*ml"))
    if not local_actions:
        return
    config = yaml.safe_load((ROOT / ".github/dependabot.yml").read_text(encoding="utf-8"))
    gh_updates = [entry for entry in config["updates"] if entry.get("package-ecosystem") == "github-actions"]
    assert gh_updates
    covered_dirs = {
        directory
        for entry in gh_updates
        for directory in (entry.get("directories") or ([entry["directory"]] if "directory" in entry else []))
    }
    assert "/" in covered_dirs
    for action_file in local_actions:
        action_dir = "/" + action_file.parent.relative_to(ROOT).as_posix()
        assert any(_dependabot_dir_matches(pattern, action_dir) for pattern in covered_dirs), (action_dir, covered_dirs)


def test_workflow_runners_are_fixed() -> None:
    for path in WORKFLOWS:
        content = path.read_text(encoding="utf-8")
        runners = re.findall(r"runs-on:\s*(\S+)", content)
        assert runners, path
        # Fixed image labels only: no -latest alias and no expression such as a matrix value.
        assert all(re.fullmatch(r"(?:ubuntu|macos|windows)-\d+(?:\.\d+)?(?:-arm)?", runner) for runner in runners), path


@pytest.mark.parametrize(
    "relative",
    [
        "skills/github/references/ci-cd/templates/cd.yml",
        "skills/gcloud/references/cloud-run/templates/deploy.yml",
    ],
)
def test_release_templates_gate_publishers_on_the_tagged_revision(relative: str) -> None:
    workflow = yaml.safe_load((ROOT / relative).read_text(encoding="utf-8"))
    jobs = workflow["jobs"]
    gate = jobs["validate"]
    assert gate.get("permissions", workflow["permissions"]) == {"contents": "read"}
    commands = [step["run"] for step in gate["steps"] if "run" in step]
    assert "mise run all" in commands
    assert any("git status --porcelain" in command and "git status --short" in command for command in commands)
    checkout = next(step for step in gate["steps"] if step.get("uses", "").startswith("actions/checkout@"))
    assert "ref" not in checkout["with"]  # Checkout the triggering tag, never moving main.

    def _needs(job_name: str) -> list[str]:
        raw = jobs[job_name].get("needs", [])
        return [raw] if isinstance(raw, str) else list(raw)

    def _reaches_validate(job_name: str, seen: set[str] | None = None) -> bool:
        visited = set() if seen is None else seen
        if job_name in visited:
            return False
        visited.add(job_name)
        direct = _needs(job_name)
        return "validate" in direct or any(_reaches_validate(parent, visited) for parent in direct)

    for name, job in jobs.items():
        if name == "validate":
            continue
        assert _reaches_validate(name), name
        assert "always(" not in job.get("if", "")
        assert not job.get("continue-on-error")


def test_container_release_promotes_only_after_digest_verification() -> None:
    path = ROOT / "skills/github/references/ci-cd/templates/cd.yml"
    steps = yaml.safe_load(path.read_text())["jobs"]["deploy-python-container"]["steps"]
    build = next(step for step in steps if step.get("uses", "").startswith("docker/build-push-action@"))
    assert build["with"]["tags"].endswith(":candidate-${{ github.sha }}")
    promotion = next(index for index, step in enumerate(steps) if step.get("name") == "Promote verified image")
    required = ("Scan every platform", "Verify image signature", "Verify platform attestations")
    for name in required:
        verified = next(index for index, step in enumerate(steps) if step.get("name") == name)
        assert verified < promotion
    assert all(not step.get("continue-on-error") and "if" not in step for step in steps)


@pytest.mark.parametrize("release_tag", ["v1.2.3", "v1.2.3\nINJECTED=value", "v1/invalid", "-invalid"])
def test_registry_promotion_preserves_digest_and_rejects_invalid_tags(tmp_path: Path, release_tag: str) -> None:
    path = ROOT / "skills/github/references/ci-cd/templates/cd.yml"
    steps = yaml.safe_load(path.read_text())["jobs"]["deploy-python-container"]["steps"]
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
    }
    result = subprocess.run(
        ["bash", "-e", "-o", "pipefail", "-c", promotion["run"]],
        env=environment,
        text=True,
        capture_output=True,
        check=False,
        timeout=30,
    )
    if release_tag != "v1.2.3":
        assert result.returncode != 0
        assert not calls.exists()
    else:
        assert result.returncode == 0, result.stderr
        assert json.loads(calls.read_text()) == [
            "buildx",
            "imagetools",
            "create",
            "--prefer-index=false",
            "--tag",
            "ghcr.io/example/project:v1.2.3",
            "--tag",
            "ghcr.io/example/project:latest",
            image,
        ]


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
    ],
)
def test_every_platform_is_verified_before_index_promotion(tmp_path: Path, problem: str) -> None:
    """Run the shipped shell/Python steps against fake registry/signing boundaries."""
    workflow = yaml.safe_load((ROOT / "skills/github/references/ci-cd/templates/cd.yml").read_text())
    job = workflow["jobs"]["deploy-python-container"]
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
"""
    )
    for name in ("docker", "trivy", "cosign"):
        path = tmp_path / name
        path.write_text(executable)
        path.chmod(0o755)
    environment = {
        "PATH": os.pathsep.join((str(tmp_path), str(Path(sys.executable).parent), os.defpath)),
        "RUNNER_TEMP": str(tmp_path),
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
    source = helper.read_text(encoding="utf-8")
    ast.parse(source, filename=str(helper), feature_version=(3, 14))
    assert "allow_abbrev=False" in source
    assert "suggest_on_error" in source
    (scripts / helper.name).write_bytes(helper.read_bytes())
    for step in steps[start:]:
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
    assert (result.returncode == 0) is (problem == "none"), result.stderr
    calls = [json.loads(line) for line in (tmp_path / "calls.jsonl").read_text().splitlines()]
    promoted = [call for call in calls if call[:4] == ["docker", "buildx", "imagetools", "create"]]
    assert bool(promoted) is (problem == "none")
    if problem == "arm64-scan":
        assert not any(call[0] == "cosign" for call in calls)
    if problem == "none":
        assert promoted[0][-1] == environment["IMAGE"]
        for prefix in (["trivy", "--config"], ["cosign", "attest"], ["cosign", "verify-attestation"]):
            assert {call[-1] for call in calls if call[:2] == prefix} == {
                f"ghcr.io/example/project@{amd64}",
                f"ghcr.io/example/project@{arm64}",
            }
