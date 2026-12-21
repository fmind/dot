from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from pathlib import Path
from types import ModuleType

import pytest
import yaml

from repo_helpers import ROOT, load_script


def _workflow_steps() -> list[dict[str, object]]:
    workflow = yaml.safe_load(
        (ROOT / "skills/gcloud/references/cloud-run/templates/deploy.yml").read_text(encoding="utf-8")
    )
    steps = workflow["jobs"]["deploy-cloud-run"]["steps"]
    assert isinstance(steps, list)
    return steps


def test_cloud_run_installs_exact_image_tools_before_push() -> None:
    steps = _workflow_steps()
    setup_index = next(
        index for index, step in enumerate(steps) if str(step.get("uses", "")).startswith("jdx/mise-action@")
    )
    push_index = next(
        index for index, step in enumerate(steps) if str(step.get("uses", "")).startswith("docker/build-push-action@")
    )
    build = steps[push_index]
    assert isinstance(build["with"], dict)
    assert build["with"]["push"] is True
    assert str(build["with"]["tags"]).endswith(":candidate-${{ github.sha }}")
    assert "continue-on-error" not in build
    first_use_index = next(
        index for index, step in enumerate(steps) if re.search(r"\b(?:cosign|trivy)\b", str(step.get("run", "")))
    )
    setup = steps[setup_index]
    setup_inputs = setup["with"]
    assert isinstance(setup_inputs, dict)

    assert setup_index < min(first_use_index, push_index)
    # One source of truth: the project's mise.toml and lock pin the image tools, not the workflow.
    assert "tool_versions" not in setup_inputs


# The launcher supplies API_KEY; an environment value cannot carry a NUL byte or a non-string type.
@pytest.mark.parametrize(
    ("api_key", "expected"),
    [
        ("literal $(text) `value`", b"literal $(text) `value`"),
        ("preserve spaces ", b"preserve spaces "),
        (None, None),
        ("", None),
        ("invalid\nline", None),
        ("invalid\rline", None),
        ("trailing newline\n", None),
    ],
)
def test_secret_seed_validates_before_starting_writer(
    tmp_path: Path, api_key: str | None, expected: bytes | None
) -> None:
    deployment = (ROOT / "skills/gcloud/references/cloud-run/references/deployment.md").read_text(encoding="utf-8")
    section = deployment.split("**Seed a runtime secret when authorized**", 1)[1]
    match = re.search(r"```bash\n(.*?)\n\s*```", section, re.DOTALL)
    assert match is not None
    tools = tmp_path / "bin"
    tools.mkdir()
    workdir = tmp_path / "work"
    workdir.mkdir()
    writer_input = tmp_path / "writer-input"
    writer_argv = tmp_path / "writer-argv"
    gcloud = tools / "gcloud"
    gcloud.write_text(
        f"#!{sys.executable}\n"
        "import json, os, pathlib, sys\n"
        'pathlib.Path(os.environ["WRITER_ARGV"]).write_text(json.dumps(sys.argv[1:]))\n'
        'pathlib.Path(os.environ["WRITER_INPUT"]).write_bytes(sys.stdin.buffer.read())\n'
    )
    gcloud.chmod(0o700)
    env = {
        "PATH": str(tools) + os.pathsep + os.environ["PATH"],
        "WRITER_INPUT": str(writer_input),
        "WRITER_ARGV": str(writer_argv),
    }
    if api_key is not None:
        env["API_KEY"] = api_key
    result = subprocess.run(
        ["bash", "-c", match[1]],
        cwd=workdir,
        env=env,
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert (result.returncode == 0) is (expected is not None), result.stderr
    # Failed validation never starts the writer.
    assert writer_input.exists() is (expected is not None)
    if expected is not None:
        assert writer_input.read_bytes() == expected
        # The value reaches the writer only on stdin, never as an argument.
        assert json.loads(writer_argv.read_text()) == [
            "secrets",
            "versions",
            "add",
            "api-key",
            "--project=<project>",
            "--data-file=-",
        ]
    # No plaintext on disk beside the snippet, and none in its output.
    assert list(workdir.iterdir()) == []
    assert result.stdout == ""
    assert not api_key or api_key not in result.stderr


@pytest.mark.parametrize("errexit", [False, True])
def test_cloud_run_build_receipt_and_runtime_identity_fail_closed(tmp_path: Path, errexit: bool) -> None:
    shell = ["bash", *(["-e"] if errexit else []), "-o", "pipefail", "-c"]
    steps = _workflow_steps()
    inputs = next(step for step in steps if step.get("name") == "Validate deployment inputs")
    build = next(step for step in steps if step.get("id") == "build")
    image = next(step for step in steps if step.get("id") == "image")
    assert steps.index(inputs) < steps.index(build) < steps.index(image)
    assert "continue-on-error" not in build
    assert "if" not in image
    digest = "sha256:" + "a" * 64
    cases = [
        ("success", digest, 0, "runtime@example.iam.gserviceaccount.com", True),
        ("failed build", digest, 7, "runtime@example.iam.gserviceaccount.com", False),
        ("missing receipt", "", 0, "runtime@example.iam.gserviceaccount.com", False),
        ("tag receipt", "image:latest", 0, "runtime@example.iam.gserviceaccount.com", False),
        ("malformed digest", "sha256:short", 0, "runtime@example.iam.gserviceaccount.com", False),
        ("multiple receipts", json.dumps([digest, digest]), 0, "runtime@example.iam.gserviceaccount.com", False),
        ("newline injection", digest + "\nINJECTED=value", 0, "runtime@example.iam.gserviceaccount.com", False),
        ("missing runtime", digest, 0, "", False),
    ]
    for name, receipt, build_exit, runtime, expected_success in cases:
        case = tmp_path / name.replace(" ", "-")
        case.mkdir()
        output = case / "output"
        environment_file = case / "environment"
        output.touch()
        environment_file.touch()
        env = {
            "PATH": "/usr/bin:/bin",
            "DIGEST": receipt,
            "GCP_RUNTIME_SA": runtime,
            "GITHUB_OUTPUT": str(output),
            "GITHUB_ENV": str(environment_file),
            "IMAGE_REPOSITORY": "europe-docker.pkg.dev/project/app/image",
            "RUNNER_TEMP": str(case),
        }
        validated = subprocess.run([*shell, str(inputs["run"])], env=env, check=False, timeout=30)
        # GitHub's default success condition prevents later steps after a failed action.
        code = validated.returncode or build_exit
        if code == 0:
            code = subprocess.run([*shell, str(image["run"])], env=env, check=False, timeout=30).returncode
        assert (code == 0) is expected_success, name
        assert output.read_text() == (
            f"ref=europe-docker.pkg.dev/project/app/image@{digest}\n" if expected_success else ""
        )
        if expected_success:
            values = dict(line.split("=", 1) for line in environment_file.read_text().splitlines())
            assert values["IMAGE"] == f"europe-docker.pkg.dev/project/app/image@{digest}"
            assert values["SBOM"] == f"{case}/sbom.cdx.json"
        else:
            assert environment_file.read_text() == ""


@pytest.mark.parametrize(
    "problem",
    [
        "none",
        "implicit-default",
        "etag-only-empty-policy",
        "disabled",
        "v2-disabled",
        "unknown-setting",
        "wrong-service",
        "service-public",
        "project-public",
        "empty-policy-object",
        "malformed-policy",
        "policy-read-fails",
        "conditional-custom-role",
    ],
)
def test_private_deployment_requires_both_access_postconditions(tmp_path: Path, problem: str) -> None:
    steps = _workflow_steps()
    deploy = next(
        step for step in steps if str(step.get("uses", "")).startswith("google-github-actions/deploy-cloudrun@")
    )
    assert "--invoker-iam-check" in str(deploy["with"])
    assert "--no-allow-unauthenticated" in str(deploy["with"])
    attest_sbom = next(step for step in steps if step.get("name") == "Verify image attestation")
    attest_prov = next(step for step in steps if step.get("name") == "Attest build provenance")
    assert steps.index(attest_sbom) < steps.index(attest_prov) < steps.index(deploy)
    verify = next(step for step in steps if step.get("name") == "Verify private invocation")
    assert steps.index(verify) > steps.index(deploy)
    service: dict[str, object] = {
        "metadata": {"name": "fixture", "annotations": {"run.googleapis.com/invoker-iam-disabled": "false"}}
    }
    policies: dict[str, object] = {"service": {"bindings": []}, "project": {"bindings": []}}
    if problem == "implicit-default":
        assert isinstance(service["metadata"], dict)
        service["metadata"].pop("annotations")
    elif problem == "etag-only-empty-policy":
        policies["service"] = {"etag": "ACAB"}
    elif problem == "v2-disabled":
        service["invokerIamDisabled"] = True
    elif problem in {"disabled", "unknown-setting"}:
        assert isinstance(service["metadata"], dict)
        service["metadata"]["annotations"]["run.googleapis.com/invoker-iam-disabled"] = (
            "true" if problem == "disabled" else "unknown"
        )
    elif problem == "wrong-service":
        assert isinstance(service["metadata"], dict)
        service["metadata"]["name"] = "other"
    elif problem in {"service-public", "project-public", "conditional-custom-role"}:
        role = "projects/fixture/roles/customInvoker" if problem == "conditional-custom-role" else "roles/run.invoker"
        policies["project" if problem == "project-public" else "service"] = {
            "bindings": [
                {
                    "role": role,
                    "members": ["allAuthenticatedUsers" if problem == "project-public" else "allUsers"],
                    "condition": {"expression": "false"},
                }
            ]
        }
    elif problem == "empty-policy-object":
        policies["service"] = {}
    elif problem == "malformed-policy":
        policies["service"] = {"bindings": "unknown"}
    fixture = {"service": service, "policies": policies, "problem": problem}
    (tmp_path / "fixture.json").write_text(json.dumps(fixture))
    executable = tmp_path / "gcloud"
    executable.write_text(
        f"#!{sys.executable}\n"
        """import json, os, sys
from pathlib import Path
fixture = json.loads(Path(os.environ["FIXTURE"]).read_text())
if "describe" in sys.argv:
    print(json.dumps(fixture["service"]))
elif fixture["problem"] == "policy-read-fails":
    sys.exit(1)
else:
    print(json.dumps(fixture["policies"]["project" if "projects" in sys.argv else "service"]))
"""
    )
    executable.chmod(0o755)
    environment = {
        "PATH": os.pathsep.join((str(tmp_path), str(Path(sys.executable).parent), os.defpath)),
        "RUNNER_TEMP": str(tmp_path),
        "FIXTURE": str(tmp_path / "fixture.json"),
        "GCP_PROJECT": "fixture-project",
        "GCP_REGION": "europe-west1",
        "CLOUDRUN_SERVICE": "fixture",
    }
    scripts = tmp_path / ".github/scripts"
    scripts.mkdir(parents=True)
    helper = ROOT / "skills/gcloud/references/cloud-run/templates/verify-private.py"
    (scripts / helper.name).write_bytes(helper.read_bytes())
    result = subprocess.run(
        ["bash", "-e", "-o", "pipefail", "-c", str(verify["run"])],
        cwd=tmp_path,
        env=environment,
        capture_output=True,
        text=True,
        timeout=60,
        check=False,
    )
    assert (result.returncode == 0) is (problem in {"none", "implicit-default", "etag-only-empty-policy"}), (
        result.stderr
    )


def _load_probe_module() -> ModuleType:
    return load_script("probe_candidate", ROOT / "skills/gcloud/references/cloud-run/templates/probe-candidate.py")


def test_probe_candidate_validates_url_fetches_token_and_checks_health_ready(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    module = _load_probe_module()
    for bad in (
        "http://cand.a.run.app",
        "https://cand.a.run.app/path",
        "https://user@cand.example.com",
        "https://169.254.169.254",
        "https://svc..a.run.app",
        "https://custom.example.com",
        "",
    ):
        with pytest.raises(ValueError, match="Candidate URL"):
            module.validate_candidate_url(bad)
    assert (
        module.validate_candidate_url("https://custom.example.com", allow_custom_domain=True)
        == "https://custom.example.com"
    )
    for reserved in ("https://metadata.google.internal", "https://svc.local", "https://box.lan"):
        with pytest.raises(ValueError, match="Candidate URL"):
            module.validate_candidate_url(reserved, allow_custom_domain=True)

    requests_seen: list[tuple[str, str, dict[str, str]]] = []
    statuses: dict[tuple[str, bool], int] = {
        ("/health", False): 403,
        ("/ready", False): 403,
        ("/health", True): 200,
        ("/ready", True): 200,
    }

    class FakeResponse:
        def __init__(self, status: int) -> None:
            self.status = status

        def read(self, _limit: int | None = None) -> bytes:
            return b'{"status":"ok"}'

    class FakeConnection:
        def __init__(self, host: str, **_kwargs: object) -> None:
            self.host = host
            self.path = ""
            self.has_auth = False

        def request(self, method: str, path: str, *, headers: dict[str, str]) -> None:
            assert method == "GET"
            self.path = path
            self.has_auth = "Authorization" in headers
            requests_seen.append((self.host, path, headers))

        def getresponse(self) -> FakeResponse:
            return FakeResponse(statuses[(self.path, self.has_auth)])

        def close(self) -> None:
            return None

    url = "https://candidate---svc-abc123.a.run.app"
    module.probe_candidate(
        url, check_unauth=True, token_fetcher=lambda _aud: "id-tok", connection_factory=FakeConnection
    )
    assert [(host, path, hdrs.get("Authorization")) for host, path, hdrs in requests_seen] == [
        ("candidate---svc-abc123.a.run.app", "/health", None),
        ("candidate---svc-abc123.a.run.app", "/ready", None),
        ("candidate---svc-abc123.a.run.app", "/health", "Bearer id-tok"),
        ("candidate---svc-abc123.a.run.app", "/ready", "Bearer id-tok"),
    ]

    statuses[("/ready", False)] = 200
    with pytest.raises(RuntimeError, match="Unauthenticated /ready returned HTTP 200"):
        module.probe_candidate(
            url, check_unauth=True, token_fetcher=lambda _aud: "id-tok", connection_factory=FakeConnection
        )
    statuses[("/ready", False)] = 403

    statuses[("/ready", True)] = 503
    with pytest.raises(RuntimeError, match="/ready returned HTTP 503"):
        module.probe_candidate(url, token_fetcher=lambda _aud: "id-tok", connection_factory=FakeConnection)

    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    gcloud = bin_dir / "gcloud"
    gcloud.write_text("#!/bin/sh\necho 'synthetic-id-token'\n")
    gcloud.chmod(0o755)
    monkeypatch.setenv("PATH", f"{bin_dir}{os.pathsep}{os.environ['PATH']}")
    assert module.fetch_identity_token(url) == "synthetic-id-token"
    gcloud.write_text("#!/bin/sh\necho 'not valid token'\n")
    with pytest.raises(RuntimeError, match="identity token"):
        module.fetch_identity_token(url)

    # --audience overrides token audience and --token-stdin skips gcloud invocation.
    statuses[("/ready", True)] = 200
    seen_aud: list[str] = []
    service_url = "https://svc-abc123.a.run.app"
    module.probe_candidate(
        url,
        audience=service_url,
        token="direct-tok",
        token_fetcher=lambda aud: seen_aud.append(aud) or "unused",
        connection_factory=FakeConnection,
    )
    assert seen_aud == []

    module.probe_candidate(
        url,
        audience=service_url,
        token_fetcher=lambda aud: seen_aud.append(aud) or "fetched-tok",
        connection_factory=FakeConnection,
    )
    assert seen_aud == [service_url]

    # Workflow generates SBOM with --scanners '' and emits service_url; .dockerignore keeps .python-version.
    steps = _workflow_steps()
    sbom_step = next(step for step in steps if step.get("name") == "Generate image SBOM")
    assert "--scanners ''" in str(sbom_step["run"])
    resolve_step = next(step for step in steps if step.get("id") == "candidate")
    assert "service_url" in str(resolve_step["run"])
    dockerignore = (ROOT / "skills/infra/references/containerize/templates/.dockerignore").read_text(encoding="utf-8")
    assert ".python-version" not in dockerignore.splitlines()
