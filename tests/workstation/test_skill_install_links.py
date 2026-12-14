"""Repository skill links coexist with other packages in the standard catalog."""

from __future__ import annotations

from pathlib import Path

import pytest

from fmind_dot.errors import DotError
from fmind_dot.sync import sync_configs


@pytest.fixture
def installation(tmp_path: Path) -> tuple[Path, Path]:
    source, home = tmp_path / "source", tmp_path / "home"
    (source / "configs").mkdir(parents=True)
    home.mkdir()
    package = source / "skills/python"
    package.mkdir(parents=True)
    (package / "SKILL.md").write_text("# Fixture\n", encoding="utf-8")
    return source, home


@pytest.mark.parametrize("rename", [False, True])
def test_retired_repository_links_are_pruned_when_owned_by_source(
    installation: tuple[Path, Path], rename: bool
) -> None:
    source, home = installation
    sync_configs(source, home=home, write=True)
    catalog = home / ".agents/skills"
    peer = catalog / "meeting-prep"
    peer.mkdir()
    (peer / "SKILL.md").write_text("# Another package\n", encoding="utf-8")
    if rename:
        (source / "skills/python").rename(source / "skills/python-workflow")
    else:
        (source / "skills/python/SKILL.md").unlink()
        (source / "skills/python").rmdir()

    preview = sync_configs(source, home=home, write=False)
    retired = next(r for r in preview if r.spec == "skills/python")
    assert retired.status == "changed"
    assert retired.reason == "removed retired link"
    assert "- symlink ~/.agents/skills/python ->" in retired.diff
    assert (catalog / "python").is_symlink()

    applied = sync_configs(source, home=home, write=True)
    assert any(r.spec == "skills/python" and r.status == "changed" for r in applied)
    assert not (catalog / "python").is_symlink()
    assert not (catalog / "python").exists()
    assert (peer / "SKILL.md").read_text(encoding="utf-8") == "# Another package\n"
    if rename:
        assert (catalog / "python-workflow").resolve() == (source / "skills/python-workflow").resolve()

    again = sync_configs(source, home=home, write=True)
    assert all(r.status == "ok" for r in again)
    assert (peer / "SKILL.md").read_text(encoding="utf-8") == "# Another package\n"


@pytest.mark.parametrize("replacement", ["directory", "link", "dangling-link", "file"])
def test_apply_preserves_retired_names_now_owned_elsewhere(installation: tuple[Path, Path], replacement: str) -> None:
    source, home = installation
    sync_configs(source, home=home, write=True)
    (source / "skills/python/SKILL.md").unlink()
    (source / "skills/python").rmdir()
    target = home / ".agents/skills/python"
    target.unlink()
    elsewhere = home / "library/python"
    if replacement == "directory":
        target.mkdir()
        (target / "SKILL.md").write_text("# Another owner\n", encoding="utf-8")
    elif replacement == "file":
        target.write_text("preserve", encoding="utf-8")
    else:
        if replacement == "link":
            elsewhere.mkdir(parents=True)
            (elsewhere / "SKILL.md").write_text("# Another owner\n", encoding="utf-8")
        target.symlink_to(elsewhere)
    sync_configs(source, home=home, write=True)
    if replacement.endswith("link"):
        assert target.readlink() == elsewhere
    elif replacement == "directory":
        assert (target / "SKILL.md").read_text(encoding="utf-8") == "# Another owner\n"
    else:
        assert target.read_text(encoding="utf-8") == "preserve"


def test_source_relocation_requires_explicit_link_repair(installation: tuple[Path, Path]) -> None:
    source, home = installation
    sync_configs(source, home=home, write=True)
    moved = source.with_name("moved-source")
    source.rename(moved)
    target = home / ".agents/skills/python"
    with pytest.raises(DotError, match="belongs to another source"):
        sync_configs(moved, home=home, write=True)
    assert target.readlink() == source.resolve() / "skills/python"
    target.unlink()
    sync_configs(moved, home=home, write=True)
    assert target.readlink() == moved.resolve() / "skills/python"
    assert (target / "SKILL.md").read_text(encoding="utf-8") == "# Fixture\n"


@pytest.mark.parametrize("conflict", ["directory", "file", "dangling-link", "catalog-link"])
def test_apply_blocks_conflicting_skill_owners(installation: tuple[Path, Path], conflict: str) -> None:
    source, home = installation
    catalog = home / ".agents/skills"
    catalog.mkdir(parents=True)
    target = catalog / "python"
    if conflict == "directory":
        target.mkdir()
        (target / "SKILL.md").write_text("preserve", encoding="utf-8")
    elif conflict == "file":
        target.write_text("preserve", encoding="utf-8")
    elif conflict == "dangling-link":
        target.symlink_to(home / "missing")
    else:
        catalog.rmdir()
        elsewhere = home / "elsewhere"
        elsewhere.mkdir()
        catalog.symlink_to(elsewhere)
        target.write_text("preserve", encoding="utf-8")
    with pytest.raises(DotError):
        sync_configs(source, home=home, write=True)
    if conflict == "dangling-link":
        assert target.readlink() == home / "missing"
    elif conflict == "directory":
        assert (target / "SKILL.md").read_text(encoding="utf-8") == "preserve"
    else:
        assert target.read_text(encoding="utf-8") == "preserve"


def test_apply_individual_skills_preserves_other_packages(installation: tuple[Path, Path]) -> None:
    source, home = installation
    package = (source / "skills/python").resolve()
    catalog = home / ".agents/skills"
    catalog.mkdir(parents=True)
    independent = home / "independent"
    independent.mkdir()
    (catalog / "meeting-prep").symlink_to(independent, target_is_directory=True)
    for _ in range(2):
        sync_configs(source, home=home, write=True)
        assert not catalog.is_symlink()
        assert (catalog / "python").is_symlink()
        assert (catalog / "python").resolve() == package
        assert (package / "SKILL.md").read_text(encoding="utf-8") == "# Fixture\n"
        assert (catalog / "meeting-prep").resolve() == independent
        assert not (source / "skills/meeting-prep").exists()

    # A later repository-name collision fails and preserves the owner.
    (catalog / "python").unlink()
    (catalog / "python").symlink_to(independent, target_is_directory=True)
    with pytest.raises(DotError, match="belongs to another source"):
        sync_configs(source, home=home, write=True)
    assert (catalog / "python").resolve() == independent


@pytest.mark.parametrize(
    "name",
    [
        "source[1]",
        "source]literal",
        "source*literal",
        "source?literal",
        "source\\literal",
        "source{one,two}",
        "source\\[1]*?{one,two}literal",
    ],
)
def test_glob_characters_in_source_path_still_protect_foreign_owners(
    installation: tuple[Path, Path], name: str
) -> None:
    source, home = installation
    moved = source.with_name(name)
    source.rename(moved)
    target = home / ".agents/skills/python"
    target.parent.mkdir(parents=True)
    foreign = home / "foreign-package"
    foreign.mkdir()
    (foreign / "SKILL.md").write_text("preserve owner\n", encoding="utf-8")
    target.symlink_to(foreign)

    with pytest.raises(DotError, match="belongs to another source"):
        sync_configs(moved, home=home, write=True)
    assert target.readlink() == foreign
    assert (foreign / "SKILL.md").read_text(encoding="utf-8") == "preserve owner\n"

    # Once the foreign link is removed, the literal checkout path links cleanly.
    target.unlink()
    sync_configs(moved, home=home, write=True)
    assert target.readlink() == (moved / "skills/python").resolve()


def test_apply_rejects_former_whole_catalog_link(installation: tuple[Path, Path]) -> None:
    source, home = installation
    catalog = home / ".agents/skills"
    catalog.parent.mkdir()
    catalog.symlink_to(source / "skills", target_is_directory=True)
    with pytest.raises(DotError, match="must be a real directory"):
        sync_configs(source, home=home, write=True)
    assert catalog.is_symlink()
    assert (source / "skills/python/SKILL.md").read_text(encoding="utf-8") == "# Fixture\n"


def test_existing_host_skill_directory_blocks_apply(installation: tuple[Path, Path]) -> None:
    source, home = installation
    link = ".gemini/config/skills"
    owned = home / link / "personal"
    owned.mkdir(parents=True)
    (owned / "SKILL.md").write_text("# Personal\n", encoding="utf-8")

    with pytest.raises(DotError, match=f"~/{link} already exists"):
        sync_configs(source, home=home, write=True)
    assert (owned / "SKILL.md").read_text(encoding="utf-8") == "# Personal\n"
