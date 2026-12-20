from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

import pytest

from fmind_dot import privacy
from fmind_dot import privacy as privacy_tokens
from fmind_dot.cli import app
from fmind_dot.errors import DotError
from fmind_dot.privacy import PRIVACY_SCHEMA
from fmind_dot.process import CommandResult, Runner
from tests.fakes import CliRunner, ScriptedRunner

_IDENT_ENV_VARS = ("EMAIL", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL", "GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME")


def _clean_home(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> Path:
    home = tmp_path / "home"
    home.mkdir(exist_ok=True)
    monkeypatch.setenv("HOME", str(home))
    monkeypatch.delenv("DOT_CONFIG_PATH", raising=False)
    for var in _IDENT_ENV_VARS:
        monkeypatch.delenv(var, raising=False)
    return home


def _git(repo: Path, *args: str, env: dict[str, str] | None = None) -> None:
    subprocess.run(["git", "-C", str(repo), *args], env=env, check=True, timeout=30)


def test_privacy_cli_clean_and_quiet_modes(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    repo = tmp_path / "repo"
    repo.mkdir()
    (repo / "notes.md").write_text("Contact contact@fmind.dev or alice@example.com\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True, timeout=30)
    monkeypatch.chdir(repo)

    res = CliRunner().invoke(app, ["privacy"])
    assert res.exit_code == 0, res.stderr
    lines = res.stdout.splitlines()
    assert lines[0].startswith("TARGET")
    assert "STATUS" in lines[0]
    assert "FINDINGS" in lines[0]
    assert "PASS" in lines[1]
    assert lines[1].endswith("  0")

    quiet = CliRunner().invoke(app, ["privacy", "--quiet"])
    assert quiet.exit_code == 0
    assert quiet.stdout == ""

    as_json = CliRunner().invoke(app, ["privacy", "--json", str(repo)])
    assert as_json.exit_code == 0
    payload = json.loads(as_json.stdout)
    assert payload["schema"] == PRIVACY_SCHEMA
    assert payload["passed"] is True
    assert len(payload["targets"]) == 1
    assert payload["targets"][0]["path"] == str(repo.resolve())
    assert payload["targets"][0]["findings"] == []

    quiet_json = CliRunner().invoke(app, ["privacy", "--json", "-q", str(repo)])
    assert quiet_json.exit_code == 0
    assert json.loads(quiet_json.stdout) == {"schema": PRIVACY_SCHEMA, "passed": True, "targets": []}


def test_privacy_cli_reports_findings_and_missing_dir(tmp_path: Path) -> None:
    repo = tmp_path / "repo"
    repo.mkdir()
    bad_email = "@".join(("alice", "internal-corp.io"))
    (repo / "leak.txt").write_text(f"email = {bad_email}\n", encoding="utf-8")
    missing = tmp_path / "missing"

    res = CliRunner().invoke(app, ["privacy", str(repo), str(missing)])
    assert res.exit_code == 1
    assert res.stdout.startswith("TARGET")
    assert "FAIL" in res.stdout
    assert "unapproved email domain 'internal-corp.io'" in res.stdout
    assert "directory not found" in res.stdout

    as_json = CliRunner().invoke(app, ["privacy", "--json", str(repo), str(missing)])
    assert as_json.exit_code == 1
    payload = json.loads(as_json.stdout)
    assert payload["schema"] == PRIVACY_SCHEMA
    assert payload["passed"] is False
    assert len(payload["targets"]) == 2
    assert not payload["targets"][0]["passed"]
    assert not payload["targets"][1]["passed"]


def test_privacy_cli_skips_generated_lockfiles(tmp_path: Path) -> None:
    repo = tmp_path / "repo"
    repo.mkdir()
    maint = "@".join(("maintainer", "thirdparty.io"))
    dev = "@".join(("dev", "thirdparty.io"))
    (repo / "uv.lock").write_text(f'email = "{maint}"\n', encoding="utf-8")
    (repo / ".mise/locks/npm-tool").mkdir(parents=True)
    (repo / ".mise/locks/npm-tool/aube-lock.yaml").write_text(f"author: {dev}\n", encoding="utf-8")

    res = CliRunner().invoke(app, ["privacy", str(repo)])
    assert res.exit_code == 0, res.stdout + res.stderr


def test_privacy_cli_honors_config_flag_and_fails_closed_when_missing(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    home = _clean_home(tmp_path, monkeypatch)

    repo = tmp_path / "repo"
    repo.mkdir()
    (repo / "notes.md").write_text("Owned by secret-client-42\n", encoding="utf-8")

    cfg = tmp_path / "client.yaml"
    cfg.write_text(
        "trust:\n"
        "  github_owners: [secret-client-42]\n"
        "  agy_projects: ['~/.local/share/chezmoi', '~/customers/*', '~/customers/vault-proj', '~/hidden-org/*']\n",
        encoding="utf-8",
    )

    flagged = CliRunner().invoke(app, ["-c", str(cfg), "privacy", "--json", str(repo)])
    assert flagged.exit_code == 1
    payload = json.loads(flagged.stdout)
    assert payload["passed"] is False
    assert any("secret-client-42" in item for item in payload["targets"][0]["findings"])

    for token in ("vault-proj", "hidden-org"):
        (repo / "notes.md").write_text(f"Project {token}\n", encoding="utf-8")
        proj_flagged = CliRunner().invoke(app, ["-c", str(cfg), "privacy", "--json", str(repo)])
        assert proj_flagged.exit_code == 1
        proj_findings = json.loads(proj_flagged.stdout)["targets"][0]["findings"]
        assert any(token in item for item in proj_findings), (token, proj_findings)

    (repo / "notes.md").write_text("Customers use chezmoi\n", encoding="utf-8")
    safe_ok = CliRunner().invoke(app, ["-c", str(cfg), "privacy", "--json", str(repo)])
    assert safe_ok.exit_code == 0, safe_ok.stdout + safe_ok.stderr

    # Secondary ~/.config/gws-* profile directories harvest non-generic profile tokens (excluding SAFE_HOST_TOKENS).
    (home / ".config/gws-personal").mkdir(parents=True)
    (home / ".config/gws-acmecorp").mkdir(parents=True)
    (repo / "notes.md").write_text("Personal workspace config\n", encoding="utf-8")
    personal_ok = CliRunner().invoke(app, ["-c", str(cfg), "privacy", "--json", str(repo)])
    assert personal_ok.exit_code == 0, personal_ok.stdout + personal_ok.stderr
    (repo / "notes.md").write_text('".config/gws-acmecorp"\n', encoding="utf-8")
    gws_flagged = CliRunner().invoke(app, ["-c", str(cfg), "privacy", "--json", str(repo)])
    assert gws_flagged.exit_code == 1
    assert any("acmecorp" in item for item in json.loads(gws_flagged.stdout)["targets"][0]["findings"])

    missing_cfg = tmp_path / "does-not-exist.yaml"
    missing = CliRunner().invoke(app, ["--config", str(missing_cfg), "privacy", "--json", str(repo)])
    assert missing.exit_code == 1
    missing_payload = json.loads(missing.stdout)
    assert missing_payload["passed"] is False
    assert any("file not found" in item for item in missing_payload["targets"][0]["findings"])

    bad_home_cfg = CliRunner().invoke(app, ["-c", "~no_such_user_xyz_99/dot.yaml", "privacy", "--json", str(repo)])
    assert bad_home_cfg.exit_code == 1
    bad_home_payload = json.loads(bad_home_cfg.stdout)
    assert bad_home_payload["passed"] is False
    assert any("invalid home prefix" in item for item in bad_home_payload["targets"][0]["findings"])


def test_privacy_git_subdir_nested_git_errors_and_unreadable_files(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    home = _clean_home(tmp_path, monkeypatch)
    (home / ".config/git").mkdir(parents=True)
    bad_gitconfig_email = "@".join(("owner", "employer-priv.net"))
    (home / ".gitconfig").write_text(f'[user]\n\temail = {bad_gitconfig_email}\n\tuser = "quoted-handle"\n')

    repo = tmp_path / "repo"
    sub = repo / "pkg"
    (sub / ".venv").mkdir(parents=True)
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True, timeout=30)
    (repo / ".gitignore").write_text(".venv/\n", encoding="utf-8")
    (sub / ".venv/pkg.txt").write_text("email = " + "@".join(("x", "thirdparty.io")) + "\n", encoding="utf-8")
    (sub / "ok.py").write_text('OK = "alice@example.com"\n', encoding="utf-8")

    # Subdirectory of a Git repo respects .gitignore.
    sub_ok = CliRunner().invoke(app, ["privacy", "--json", str(sub)])
    assert sub_ok.exit_code == 0, sub_ok.stdout + sub_ok.stderr

    # ~/.gitconfig email and quoted user token are each detected independently.
    for token in ("employer-priv", "quoted-handle"):
        (sub / "leak.txt").write_text(f"Using {token}\n", encoding="utf-8")
        sub_leak = CliRunner().invoke(app, ["privacy", "--json", str(sub)])
        assert sub_leak.exit_code == 1
        findings = json.loads(sub_leak.stdout)["targets"][0]["findings"]
        assert any(token in f for f in findings), (token, findings)
    (sub / "leak.txt").unlink()

    # Working-tree scan skips NUL-containing binary files identically to --staged.
    (sub / "blob.bin").write_bytes(b"\x00\x01" + bad_gitconfig_email.encode("utf-8"))
    bin_ok = CliRunner().invoke(app, ["privacy", "--json", str(sub)])
    assert bin_ok.exit_code == 0, bin_ok.stdout + bin_ok.stderr
    (sub / "blob.bin").unlink()

    # Non-git parent prunes nested .git/.
    parent = tmp_path / "non-git-parent"
    (parent / "nested/.git").mkdir(parents=True)
    (parent / "nested/.git/config").write_text("email = " + "@".join(("x", "internal-git.io")) + "\n")
    non_git = CliRunner().invoke(app, ["privacy", "--json", str(parent)])
    assert non_git.exit_code == 0

    # Corrupt .git and dangling .git symlink fail closed (at root and in subdirectories) without a traceback.
    corrupt = tmp_path / "corrupt"
    corrupt_sub = corrupt / "pkg"
    corrupt_sub.mkdir(parents=True)
    (corrupt / ".git").write_text("gitdir: /nonexistent/gitdir\n", encoding="utf-8")
    for target in (corrupt, corrupt_sub):
        corrupt_res = CliRunner().invoke(app, ["privacy", "--json", str(target)])
        assert corrupt_res.exit_code == 1
        corrupt_payload = json.loads(corrupt_res.stdout)
        assert corrupt_payload["passed"] is False
        assert any("git rev-parse failed" in f for f in corrupt_payload["targets"][0]["findings"])

    dangling = tmp_path / "dangling-git"
    dangling_sub = dangling / "pkg"
    dangling_sub.mkdir(parents=True)
    (dangling / ".git").symlink_to(tmp_path / "missing-gitdir")
    for target in (dangling, dangling_sub):
        dangling_res = CliRunner().invoke(app, ["privacy", "--json", str(target)])
        assert dangling_res.exit_code == 1
        assert any("git rev-parse failed" in f for f in json.loads(dangling_res.stdout)["targets"][0]["findings"])

    # Corrupt branch ref (loose or packed) or detached invalid HEAD fails closed instead of pretending unborn.
    broken_head = tmp_path / "broken-head"
    broken_head.mkdir()
    subprocess.run(["git", "-C", str(broken_head), "init", "-q"], check=True, timeout=30)
    (broken_head / ".git/HEAD").write_text("0" * 40 + "\n", encoding="utf-8")
    broken_res = CliRunner().invoke(app, ["privacy", "--json", str(broken_head)])
    assert broken_res.exit_code == 1
    assert any("git rev-parse HEAD failed" in f for f in json.loads(broken_res.stdout)["targets"][0]["findings"])

    corrupt_ref = tmp_path / "corrupt-ref"
    corrupt_ref.mkdir()
    subprocess.run(["git", "-C", str(corrupt_ref), "init", "-q", "-b", "main"], check=True, timeout=30)
    (corrupt_ref / ".git/refs/heads/main").write_text("not-a-sha\n", encoding="utf-8")
    corrupt_ref_res = CliRunner().invoke(app, ["privacy", "--json", str(corrupt_ref)])
    assert corrupt_ref_res.exit_code == 1
    assert any("git rev-parse HEAD failed" in f for f in json.loads(corrupt_ref_res.stdout)["targets"][0]["findings"])

    packed_corrupt = tmp_path / "packed-corrupt"
    packed_corrupt.mkdir()
    subprocess.run(["git", "-C", str(packed_corrupt), "init", "-q", "-b", "main"], check=True, timeout=30)
    (packed_corrupt / ".git/packed-refs").write_text(
        f"# pack-refs with: peeled fully-peeled sorted\n{'1' * 40} refs/heads/main\n", encoding="utf-8"
    )
    packed_res = CliRunner().invoke(app, ["privacy", "--json", str(packed_corrupt)])
    assert packed_res.exit_code == 1
    assert any("git rev-parse HEAD failed" in f for f in json.loads(packed_res.stdout)["targets"][0]["findings"])

    # Broken global gitconfig fails closed on a plain directory instead of silently skipping git detection.
    bad_cfg = tmp_path / "bad-gitconfig"
    bad_cfg.write_text("[broken\n", encoding="utf-8")
    plain_dir = tmp_path / "plain-for-bad-cfg"
    plain_dir.mkdir()
    monkeypatch.setenv("GIT_CONFIG_GLOBAL", str(bad_cfg))
    bad_cfg_res = CliRunner().invoke(app, ["privacy", "--json", str(plain_dir)])
    monkeypatch.delenv("GIT_CONFIG_GLOBAL", raising=False)
    assert bad_cfg_res.exit_code == 1
    assert any("git rev-parse failed" in f for f in json.loads(bad_cfg_res.stdout)["targets"][0]["findings"])

    # Unreadable regular file fails closed instead of being silently skipped.
    if os.geteuid() != 0:
        unreadable = sub / "secret.txt"
        unreadable.write_text("ok\n", encoding="utf-8")
        unreadable.chmod(0o000)
        try:
            unreadable_res = CliRunner().invoke(app, ["privacy", "--json", str(sub)])
            assert unreadable_res.exit_code == 1
            assert any(
                "secret.txt: unreadable file" in f for f in json.loads(unreadable_res.stdout)["targets"][0]["findings"]
            )
        finally:
            unreadable.chmod(0o600)
            unreadable.unlink()


def test_privacy_staged_scans_index_blobs_and_rejects_non_git(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    home = _clean_home(tmp_path, monkeypatch)

    non_git = tmp_path / "plain"
    non_git.mkdir()
    non_git_res = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(non_git)])
    assert non_git_res.exit_code == 1
    assert any(
        "--staged requires a Git repository" in f for f in json.loads(non_git_res.stdout)["targets"][0]["findings"]
    )

    repo = tmp_path / "repo"
    repo.mkdir()
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True, timeout=30)
    subprocess.run(["git", "-C", str(repo), "config", "user.name", "Alice"], check=True, timeout=30)
    subprocess.run(["git", "-C", str(repo), "config", "user.email", "github@fmind.dev"], check=True, timeout=30)
    bad_email = "@".join(("alice", "staged-leak.io"))
    sample = repo / "notes.md"
    # Stage a leak, then fix only the working tree: --staged must still catch the staged blob.
    sample.write_text(f"Contact {bad_email}\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "notes.md"], check=True, timeout=30)
    sample.write_text("Contact alice@example.com\n", encoding="utf-8")

    staged_leak = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(repo)])
    assert staged_leak.exit_code == 1
    assert json.loads(staged_leak.stdout)["targets"][0]["findings"] == [
        (
            f"notes.md: unapproved email domain 'staged-leak.io' in {bad_email!r}; "
            "use fmind.dev, fmind.ai, or RFC 2606 domains (@example.com, @example.test)"
        )
    ]

    # Stage the clean version, then add an unstaged leak: --staged must pass.
    subprocess.run(["git", "-C", str(repo), "add", "notes.md"], check=True, timeout=30)
    sample.write_text(f"Unstaged {bad_email}\n", encoding="utf-8")
    (repo / "binary.bin").write_bytes(b"\x00\x01" + bad_email.encode("utf-8"))
    subprocess.run(["git", "-C", str(repo), "add", "binary.bin"], check=True, timeout=30)
    staged_clean = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(repo)])
    assert staged_clean.exit_code == 0, staged_clean.stdout + staged_clean.stderr

    # Post-commit typechange (T): symlink->file leak must be caught.
    subprocess.run(["git", "-C", str(repo), "rm", "-q", "-f", "--cached", "binary.bin"], check=True, timeout=30)
    (repo / "target.txt").write_text("clean\n", encoding="utf-8")
    (repo / "swap.txt").symlink_to("target.txt")
    subprocess.run(["git", "-C", str(repo), "add", "target.txt", "swap.txt"], check=True, timeout=30)
    git_env = {
        "GIT_AUTHOR_NAME": "Fmind",
        "GIT_AUTHOR_EMAIL": "dev@fmind.dev",
        "GIT_COMMITTER_NAME": "Fmind",
        "GIT_COMMITTER_EMAIL": "dev@fmind.dev",
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": "/dev/null",
    }
    subprocess.run(["git", "-C", str(repo), "commit", "-q", "-m", "init"], env=git_env, check=True, timeout=30)
    (repo / "swap.txt").unlink()
    (repo / "swap.txt").write_text(f"Leaked {bad_email}\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "swap.txt"], check=True, timeout=30)
    typechange_res = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(repo)])
    assert typechange_res.exit_code == 1
    tc_findings = json.loads(typechange_res.stdout)["targets"][0]["findings"]
    assert any("swap.txt: unapproved email domain 'staged-leak.io'" in f for f in tc_findings)

    # Subdirectory staged scan respects root-relative lockfile skips via --relative.
    sub = repo / "sub"
    sub.mkdir()
    (sub / "uv.lock").write_text(f'email = "{bad_email}"\n', encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "sub/uv.lock"], check=True, timeout=30)
    sub_res = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(sub)])
    assert sub_res.exit_code == 0, sub_res.stdout + sub_res.stderr

    # --staged scans staged index blobs + pending identity only (not historical commits); full scan catches history.
    (home / ".config").mkdir(parents=True, exist_ok=True)
    (home / ".config/dot.yaml").write_text("trust:\n  github_owners: [secretcorp]\n", encoding="utf-8")
    subprocess.run(
        ["git", "-C", str(repo), "commit", "--allow-empty", "-q", "-m", "token-in-email"],
        env=git_env | {"GIT_AUTHOR_EMAIL": "secretcorp@fmind.dev"},
        check=True,
        timeout=30,
    )
    staged_clean_after_hist = CliRunner().invoke(app, ["privacy", "--staged", "--json", str(repo)])
    assert staged_clean_after_hist.exit_code == 0, staged_clean_after_hist.stdout
    full_hist = CliRunner().invoke(app, ["privacy", "--json", str(repo)])
    assert full_hist.exit_code == 1
    commit_findings = json.loads(full_hist.stdout)["targets"][0]["findings"]
    assert any("author email contains local workstation identifier 'secretcorp'" in f for f in commit_findings)


def test_scan_staged_blobs_fail_closed_and_size_limit(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    # Missing, malformed, non-zero exit, DotError, and oversized blobs all fail closed cleanly.
    sha = "1" * 40
    for meta_out, expected in (
        (f"{sha} missing\n", "unreadable staged blob (missing)"),
        (f"{sha} bad-header\n", "unexpected git cat-file header"),
        ("", "unexpected output line count"),
    ):
        runner = ScriptedRunner({"git"}, run=lambda *_a, out=meta_out: CommandResult(out, "", 0))
        assert any(expected in f for f in privacy.scan_staged_blobs(runner, tmp_path, [("a.txt", sha)], None))

    err_runner = ScriptedRunner({"git"}, run=lambda *_a: CommandResult("", "fatal: bad object\n", 128))
    assert any(
        "fatal: bad object" in f for f in privacy.scan_staged_blobs(err_runner, tmp_path, [("a.txt", sha)], None)
    )

    raise_runner = ScriptedRunner({"git"}, run=lambda *_a: (_ for _ in ()).throw(DotError("boom")))
    assert any("DotError" in f for f in privacy.scan_staged_blobs(raise_runner, tmp_path, [("a.txt", sha)], None))

    monkeypatch.setattr(privacy, "_MAX_TEXT_BLOB_BYTES", 32)
    over_runner = ScriptedRunner(
        {"git"},
        run=lambda args, *_a: (
            CommandResult("x" * 40, "", 0)
            if args[1:3] == ["cat-file", "blob"]
            else CommandResult(f"{sha} blob 40\n", "", 0)
        ),
    )
    assert privacy.scan_staged_blobs(over_runner, tmp_path, [("huge.txt", sha)], None) == [
        "huge.txt: staged text blob exceeds size limit"
    ]

    # Failing oversized binary check returns a git error instead of misreporting size limit.
    over_err_runner = ScriptedRunner(
        {"git"},
        run=lambda args, *_a: (
            CommandResult("", "fatal: missing blob\n", 128)
            if "diff" in args and "--numstat" in args
            else CommandResult(f"{sha} blob 40\n", "", 0)
        ),
    )
    over_err = privacy.scan_staged_blobs(over_err_runner, tmp_path, [("huge.txt", sha)], None)
    assert any("fatal: missing blob" in f for f in over_err)
    assert not any("exceeds size limit" in f for f in over_err)

    # Real staged oversized binary blob (contains NUL) is skipped, matching working-tree scans.
    bin_repo = tmp_path / "bin-repo"
    bin_repo.mkdir()
    subprocess.run(["git", "init", "-q", str(bin_repo)], check=True, timeout=15)
    (bin_repo / "large.bin").write_bytes(b"\x00" + b"x" * 63)
    subprocess.run(["git", "-C", str(bin_repo), "add", "large.bin"], check=True, timeout=15)
    bin_sha = subprocess.check_output(
        ["git", "-C", str(bin_repo), "rev-parse", ":large.bin"], text=True, timeout=15
    ).strip()
    assert privacy.scan_staged_blobs(Runner(), bin_repo, [("large.bin", bin_sha)], None) == []


@pytest.mark.parametrize(
    ("template", "expected"),
    [
        ("Name <{}>", "alice"),
        ("mailto:{}", "alice"),
        ("https://host/{}", "alice"),
        ("\\n{}", "alice"),
        ("x\\{}", None),
        ("bob.{}", "bob.alice"),
    ],
)
def test_email_pattern_delimiters(template: str, expected: str | None) -> None:
    dom = ".".join(("corp", "io"))
    m = privacy_tokens.EMAIL_PATTERN.search(template.format(f"alice@{dom}"))
    assert (m.group(1) if m else None) == (f"{expected}@{dom}" if expected else None)


def test_privacy_findings_and_fail_closed(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    repo, home = tmp_path / "repo", tmp_path / "home"
    repo.mkdir()
    (home / ".config/git").mkdir(parents=True)
    (home / ".config/dot.yaml").write_text(
        "pull:\n  directories:\n    - ~/code/acme-internal/\ntrust:\n  github_owners:\n    - acme-corp\n"
    )
    (home / ".gemini/antigravity-cli").mkdir(parents=True)
    (home / ".gemini/antigravity-cli/settings.json").write_text(
        '{"gcp": {"project": "agy-private-proj-42", "location": "eu"}}\n'
    )
    bad_gcloud_acct = "@".join(("ops", "alpha-tenant.net"))
    (home / ".config/gcloud/configurations").mkdir(parents=True)
    (home / ".config/gcloud/configurations/config_customer-alpha").write_text(
        f"[core]\nproject = gcloud-priv-proj-77\naccount = {bad_gcloud_acct}\n[billing]\nquota_project = alpha-quota-11\n"
    )
    (home / ".databrickscfg").write_text(
        "[DEFAULT]\nhost = https://dbc-tenant99.cloud.databricks.com\ntoken = dapi-do-not-extract-this\n[beta-profile]\n"
    )
    bad_work, bad_peer = "@".join(("alice", "acmecorp.net")), "@".join(("bob", "corp-domain.io"))
    (home / ".config/git/config.acmecorp").write_text(f"[user]\n\temail = {bad_work}\n\tuser = alice-partner\n")
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True, timeout=30)
    (repo / "sample.py").write_text('SEND_AS = "github@fmind.dev"\nSA = "bot@example.iam.gserviceaccount.com"\n')
    subprocess.run(["git", "-C", str(repo), "add", "sample.py"], check=True, timeout=30)
    env = (
        os.environ
        | dict.fromkeys(("GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"), "github@fmind.dev")
        | {"GIT_AUTHOR_NAME": "F", "GIT_COMMITTER_NAME": "F"}
    )
    subprocess.run(
        ["git", "-C", str(repo), "-c", "commit.gpgsign=false", "commit", "-q", "-m", "ok"],
        env=env,
        check=True,
        timeout=30,
    )
    assert privacy.privacy_findings(repo, home=home) == []

    for leaked in (
        "acme-internal",
        "acme-corp",
        "agy-private-proj-42",
        "gcloud-priv-proj-77",
        "customer-alpha",
        "alpha-quota-11",
        "alpha-tenant",
        "dbc-tenant99",
        "beta-profile",
    ):
        (repo / "sample.py").write_text(f'BAD = "{bad_peer}"\nPROJ = "{leaked}"\n')
        findings = privacy.privacy_findings(repo, home=home)
        assert any("unapproved email domain 'corp-domain.io'" in f for f in findings)
        assert any(f"local workstation identifier '{leaked}'" in f for f in findings)
    # Multiple distinct local tokens in the same file are all reported.
    (repo / "sample.py").write_text('A = "acme-corp"\nB = "dbc-tenant99"\n')
    multi = privacy.privacy_findings(repo, home=home)
    assert any("'acme-corp'" in f for f in multi)
    assert any("'dbc-tenant99'" in f for f in multi)
    # Secrets inside .databrickscfg must never be extracted as tokens.
    assert "dapi-do-not-extract-this" not in privacy_tokens.workstation_tokens(home)
    (repo / "sample.py").write_text('OK = "alice@example.com"\n')
    assert privacy.privacy_findings(repo, home=home) == []
    subprocess.run(["git", "-C", str(repo), "add", "sample.py"], check=True, timeout=30)
    subprocess.run(
        ["git", "-C", str(repo), "-c", "commit.gpgsign=false", "commit", "-q", "-m", "bad"],
        env=env | {"GIT_AUTHOR_EMAIL": bad_work},
        check=True,
        timeout=30,
    )
    assert any(f"unapproved author email {bad_work!r}" in f for f in privacy.privacy_findings(repo, home=home))

    (home / ".config/git/config.acmecorp").unlink()
    (home / ".gemini/antigravity-cli/settings.json").unlink()
    (home / ".config/gcloud/configurations/config_customer-alpha").unlink()
    (home / ".databrickscfg").unlink()
    monkeypatch.setattr(privacy.socket, "gethostname", lambda: "workbench.example.test")
    (home / ".config/dot.yaml").write_text(
        "trust:\n  github_owners: [acme-corp]\nprivacy:\n  allowed_tokens: [WorkBench]\n"
    )
    (home / ".config/dot.work.yaml").write_text("pull:\n  directories: [~/work/secondary-org]\n")
    monkeypatch.setenv("HOME", str(home))
    custom_gcloud = tmp_path / "alt-gcloud"
    (custom_gcloud / "configurations").mkdir(parents=True)
    (custom_gcloud / "configurations/config_default").write_text("[core]\nproject = custom-gcloud-proj\n")
    monkeypatch.setenv("CLOUDSDK_CONFIG", str(custom_gcloud))
    monkeypatch.setenv("ANTIGRAVITY_CLOUD_PROJECT", "env-private-proj-99")
    monkeypatch.setenv("GWS_PROJECT", "gws-priv-proj-88")
    monkeypatch.setenv("DATABRICKS_HOST", "https://acme-ws.cloud.databricks.com")
    assert privacy_tokens.workstation_tokens(home, include_hostname=True) == {
        "acme-corp",
        "acme-ws",
        "custom-gcloud-proj",
        "env-private-proj-99",
        "gws-priv-proj-88",
        "secondary-org",
    }
    # Official Databricks account-console hosts and personal Gmail accounts must not pollute SAFE_HOST_TOKENS.
    personal_gmail = "@".join(("someone", "gmail.com"))
    (custom_gcloud / "configurations/config_personal").write_text(f"[core]\naccount = {personal_gmail}\n")
    monkeypatch.setenv("DATABRICKS_HOST", "https://accounts.cloud.databricks.com")
    personal_tokens = privacy_tokens.workstation_tokens(home, include_hostname=True)
    assert "accounts" not in personal_tokens
    assert "gmail" not in personal_tokens
    assert {"gmail.com"}.issubset(personal_tokens)
    # Malformed DATABRICKS_HOST env skips cleanly while malformed ~/.databrickscfg raises contextual ValueError.
    monkeypatch.setenv("DATABRICKS_HOST", "https://[broken")
    assert "acme-corp" in privacy_tokens.workstation_tokens(home)
    (home / ".databrickscfg").write_text("[DEFAULT]\nhost = https://[broken\n")
    with pytest.raises(ValueError, match=r"\.databrickscfg.*invalid host URL"):
        privacy_tokens.workstation_tokens(home)
    (home / ".databrickscfg").unlink()
    # Env project tokens and CLOUDSDK_CONFIG must not leak when inspecting an unrelated synthetic home.
    other_home = tmp_path / "other-home"
    other_home.mkdir()
    assert "env-private-proj-99" not in privacy_tokens.workstation_tokens(other_home)
    assert "custom-gcloud-proj" not in privacy_tokens.workstation_tokens(other_home)


@pytest.mark.parametrize(
    "payload",
    [
        b"trust:\n  github_owners: [secret-corp-token\n",
        b"\xff\xfe",
        pytest.param(b"[" * 1200 + b"]" * 1200, id="deep-nesting"),
        b"- not-map\n",
    ],
)
def test_privacy_invalid_configs_and_ssh_comments(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, payload: bytes
) -> None:
    repo, home = tmp_path / "repo", tmp_path / "home"
    repo.mkdir()
    (home / ".config/git").mkdir(parents=True)
    (repo / "sample.py").write_text('OK = "alice@example.com"\n')
    (home / ".config/dot.yaml").write_bytes(payload)
    findings = privacy.privacy_findings(repo, home=home)
    assert len(findings) == 1
    assert "cannot load local privacy tokens" in findings[0]
    assert "secret-corp-token" not in findings[0]

    (home / ".config/dot.yaml").unlink()
    (home / ".config/git/config.work").write_bytes(b"\xff\xfe")
    assert any("config.work: cannot load local privacy tokens" in f for f in privacy.privacy_findings(repo, home=home))
    (home / ".config/git/config.work").unlink()

    ed, rsa = "ssh-ed25519", "ssh-rsa"
    (repo / "allowed_signers").write_text(f"{ed} AAAA git-signing@fmind.dev\n{ed} AAAA fmind@studio\n{rsa} AAAA= box\n")
    assert [f.split(" may ")[0] for f in privacy.privacy_findings(repo, home=home)] == [
        "allowed_signers: SSH key comment 'box'",
        "allowed_signers: SSH key comment 'fmind@studio'",
    ]

    override = tmp_path / "dot.custom.yaml"
    override.write_text("trust:\n  github_owners: [custom-org-99]\n")
    linked = tmp_path / "linked-home"
    linked.symlink_to(home, target_is_directory=True)
    (repo / "allowed_signers").unlink()
    (repo / "sample.py").write_text('LEAK = "custom-org-99"\n')
    monkeypatch.setenv("HOME", str(linked))
    monkeypatch.setenv("DOT_CONFIG_PATH", str(override))
    assert any(
        "local workstation identifier 'custom-org-99'" in f
        for f in privacy.privacy_findings(repo, include_hostname=False)
    )


def test_privacy_catches_home_user_fqdn_nested_dirs_commit_messages_and_pending_ident(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    home = tmp_path / "alice-partner"
    (home / ".config").mkdir(parents=True)
    (home / ".config/dot.yaml").write_text(
        "pull:\n  directories:\n    - ~/work/client-alpha/services\ntrust:\n  agy_projects:\n    - ~/customers/acme-*\n"
    )
    (home / ".config/dot.partner-ops.yaml").write_text("pull: {}\n")
    monkeypatch.setattr(privacy.socket, "gethostname", lambda: "macbook.corp-beta.internal")
    tokens = privacy_tokens.workstation_tokens(home, include_hostname=True)
    assert {"alice-partner", "client-alpha", "acme", "partner-ops", "corp-beta"} <= tokens
    assert "services" not in tokens
    assert "macbook" not in tokens
    assert not privacy_tokens.is_allowed_email_domain("corp.io@.fmind.dev")

    repo = tmp_path / "repo"
    repo.mkdir()
    subprocess.run(["git", "-C", str(repo), "init", "-q"], check=True, timeout=30)
    subprocess.run(["git", "-C", str(repo), "config", "user.name", "Alice"], check=True, timeout=30)
    (repo / "clean.txt").write_text("clean\n", encoding="utf-8")
    (repo / "client-alpha-notes.txt").write_text("ok\n", encoding="utf-8")
    (repo / "link.txt").symlink_to("/Users/alice-partner/secret")
    subprocess.run(
        ["git", "-C", str(repo), "add", "clean.txt", "client-alpha-notes.txt", "link.txt"], check=True, timeout=30
    )
    base_env = {
        **os.environ,
        "HOME": str(home),
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_AUTHOR_EMAIL": "github@fmind.dev",
        "GIT_COMMITTER_EMAIL": "github@fmind.dev",
        "GIT_AUTHOR_NAME": "Alice",
        "GIT_COMMITTER_NAME": "Alice",
    }
    # Pending staged work identity, filename, and symlink target are caught before commit creation.
    for var in ("EMAIL", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL", "GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"):
        monkeypatch.delenv(var, raising=False)
    bad_work = "@".join(("alice", "corp-beta.net"))
    monkeypatch.setenv("GIT_AUTHOR_EMAIL", bad_work)
    monkeypatch.setenv("GIT_AUTHOR_NAME", "Alice (alice-partner)")
    staged = privacy.privacy_findings(repo, home=home, include_hostname=True, staged=True)
    assert any(f"git staged identity: unapproved author email {bad_work!r}" in f for f in staged)
    assert any(
        "git staged identity: author name contains local workstation identifier 'alice-partner'" in f for f in staged
    )
    assert any("client-alpha-notes.txt: path contains local workstation identifier 'client-alpha'" in f for f in staged)
    assert any("link.txt: contains local workstation identifier 'alice-partner'" in f for f in staged)
    monkeypatch.delenv("GIT_AUTHOR_EMAIL", raising=False)
    monkeypatch.delenv("GIT_AUTHOR_NAME", raising=False)

    # author.email git config key and EMAIL env fallback are caught on --staged.
    subprocess.run(["git", "-C", str(repo), "config", "author.email", bad_work], check=True, timeout=30)
    cfg_staged = privacy.privacy_findings(repo, home=home, include_hostname=True, staged=True)
    assert any(f"git staged identity: unapproved author email {bad_work!r}" in f for f in cfg_staged)
    subprocess.run(["git", "-C", str(repo), "config", "--unset", "author.email"], check=True, timeout=30)
    monkeypatch.setenv("EMAIL", bad_work)
    env_staged = privacy.privacy_findings(repo, home=home, include_hostname=True, staged=True)
    assert any(f"git staged identity: unapproved committer email {bad_work!r}" in f for f in env_staged)
    monkeypatch.delenv("EMAIL", raising=False)

    # Commit messages (including trailers with unapproved emails and \x1e) and author names are caught in history.
    coauthor = "@".join(("bob", "corp-beta.net"))
    subprocess.run(
        [
            "git",
            "-C",
            str(repo),
            "-c",
            "commit.gpgsign=false",
            "commit",
            "-q",
            "-m",
            f"chore: sync \x1e client-alpha config\n\nCo-authored-by: Bob <{coauthor}>",
        ],
        env=base_env | {"GIT_AUTHOR_NAME": "alice-partner"},
        check=True,
        timeout=30,
    )
    findings = privacy.privacy_findings(repo, home=home, include_hostname=True)
    assert any("author name contains local workstation identifier 'alice-partner'" in f for f in findings)
    assert any("commit message contains local workstation identifier 'client-alpha'" in f for f in findings)
    assert any(f"commit message contains unapproved email {coauthor!r}" in f for f in findings)
    assert any("link.txt: symlink target contains local workstation identifier 'alice-partner'" in f for f in findings)
