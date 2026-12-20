"""Exercise declarative shell profile blocks in configs/shell.yaml via dot sync."""

from __future__ import annotations

import os
import shutil
import subprocess
from pathlib import Path

import pytest

from fmind_dot.sync import sync_configs
from repo_helpers import ROOT

TARGETS: dict[str, tuple[str, str, str]] = {
    ".bashrc": ("linux", "# chezmoi: mise-bash-path", "mise activate bash"),
    ".profile": ("linux", "# chezmoi: mise-bash-integration", "export PATH="),
    ".zprofile": ("darwin", "# chezmoi: mise-zsh-integration", "HOME}/.local/bin:${PATH}"),
    ".zshrc": ("darwin", "# chezmoi: mise-zsh-activation", "mise activate zsh"),
}


def render_shell_target(tmp_path: Path, filename: str, content: str, *, os_name: str = "linux") -> str:
    source = tmp_path / "source"
    home = tmp_path / "home"
    (source / "configs").mkdir(parents=True, exist_ok=True)
    home.mkdir(exist_ok=True)
    shutil.copyfile(ROOT / "configs/shell.yaml", source / "configs/shell.yaml")
    target = home / filename
    if content:
        target.write_text(content, encoding="utf-8")
    elif target.exists():
        target.unlink()
    sync_configs(source, home=home, os_name=os_name, write=True)
    return target.read_text(encoding="utf-8")


@pytest.mark.parametrize("filename", sorted(TARGETS))
@pytest.mark.parametrize("existing", ["", "export FOO=1\n"], ids=["empty", "existing"])
def test_shell_blocks_preserve_target_and_are_repeatable(tmp_path: Path, filename: str, existing: str) -> None:
    os_name, marker, activation = TARGETS[filename]
    first = render_shell_target(tmp_path, filename, existing, os_name=os_name)
    assert existing.strip() in first
    assert first.count(marker) == 1
    assert first.count(activation) == 1
    assert "Docs:" not in first
    # Shell installers append with `>>`; a missing newline would merge their line into the block.
    assert first.splitlines()[-1].startswith("# chezmoi: end mise-")
    assert first.endswith("\n")
    assert render_shell_target(tmp_path, filename, first, os_name=os_name) == first


@pytest.mark.parametrize("filename", sorted(TARGETS))
def test_shell_blocks_rewrite_stale_block_in_place(tmp_path: Path, filename: str) -> None:
    os_name, marker, _activation = TARGETS[filename]
    end = marker.replace("chezmoi: ", "chezmoi: end ")
    current = render_shell_target(tmp_path, filename, "export BEFORE=1\n", os_name=os_name)
    stale = current.replace(f"{marker}\n", f"{marker}\n# stale line\n") + "export AFTER=1\n"
    rewritten = render_shell_target(tmp_path, filename, stale, os_name=os_name)
    assert rewritten == current + "export AFTER=1\n"
    assert rewritten.count(end) == 1


def test_shell_blocks_ignore_prefix_and_orphan_end_markers(tmp_path: Path) -> None:
    prefix = "# chezmoi: mise-bash-integration-extra\nexport EXTRA=1\n# chezmoi: end mise-bash-integration-extra\n"
    rendered = render_shell_target(tmp_path, ".profile", prefix)
    assert prefix in rendered
    assert rendered.count("# chezmoi: mise-bash-integration\n") == 1
    orphan_end = "export USER_VAR=1\n# chezmoi: end mise-bash-integration\n"
    with_orphan = render_shell_target(tmp_path, ".profile", orphan_end)
    assert "# chezmoi: mise-bash-integration\n" in with_orphan
    assert "export USER_VAR=1\n" in with_orphan


def test_shell_blocks_leave_legacy_begin_only_marker_untouched(tmp_path: Path) -> None:
    legacy = "# chezmoi: mise-bash-integration\nexport LEGACY=1\n"
    assert render_shell_target(tmp_path, ".profile", legacy) == legacy


@pytest.mark.parametrize("shell", ["sh", "bash"])
def test_profile_only_exposes_mise_shims(tmp_path: Path, shell: str) -> None:
    profile = render_shell_target(tmp_path, ".profile", "")
    assert "mise activate" not in profile
    environment = {key: value for key, value in os.environ.items() if key != "BASH_VERSION"}
    environment.update(HOME=str(tmp_path), PATH="/usr/bin:/bin")
    command = profile + '\nprintf "%s\\n" "$PATH"\n'
    result = subprocess.run(
        [shell, "-c", command], env=environment, capture_output=True, text=True, check=False, timeout=30
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout.startswith(f"{tmp_path}/.local/share/mise/shims:")


def test_profile_keeps_bashrc_activation_ahead_of_shims(tmp_path: Path) -> None:
    profile = render_shell_target(tmp_path, ".profile", "")
    # Debian-style .profile sources .bashrc first, whose activation already placed tools before the shims.
    activated = f"{tmp_path}/.local/share/mise/installs/python/bin:/usr/bin:{tmp_path}/.local/share/mise/shims:/bin"
    environment = {key: value for key, value in os.environ.items() if key != "BASH_VERSION"}
    environment.update(HOME=str(tmp_path), PATH=activated)
    result = subprocess.run(
        ["sh", "-c", profile + '\nprintf "%s\\n" "$PATH"\n'],
        env=environment,
        capture_output=True,
        text=True,
        check=False,
        timeout=30,
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout.strip() == activated
