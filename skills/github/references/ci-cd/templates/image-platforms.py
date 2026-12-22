#!/usr/bin/env python3
"""Print validated runnable platform/digest pairs from a Buildx image index."""

from __future__ import annotations

import argparse
import json
import re
import sys
from collections.abc import Sequence
from pathlib import Path

_PLATFORM_RE = re.compile(r"^[a-z0-9._-]+/[a-z0-9._-]+(?:/[a-z0-9._-]+)?$")
_DIGEST_RE = re.compile(r"^sha256:[0-9a-f]{64}$")


def _canonical_platform(name: str) -> str:
    if name == "linux/arm64/v8":
        return "linux/arm64"
    if name == "linux/amd64/v1":
        return "linux/amd64"
    return name


def _parse_manifest_entry(item: object) -> tuple[str, str] | None:
    if not isinstance(item, dict) or not isinstance(item.get("platform"), dict):
        raise TypeError("Malformed manifest entry")
    platform = item["platform"]
    annotations = item.get("annotations")
    if annotations is not None and not isinstance(annotations, dict):
        raise TypeError("Malformed manifest annotations")
    if (
        platform == {"architecture": "unknown", "os": "unknown"}
        and (annotations or {}).get("vnd.docker.reference.type") == "attestation-manifest"
    ):
        return None  # BuildKit provenance is not a runnable platform.
    os_name, arch, digest = platform["os"], platform["architecture"], item["digest"]
    variant = platform.get("variant")
    if (
        not isinstance(os_name, str)
        or not isinstance(arch, str)
        or not isinstance(digest, str)
        or (variant is not None and not isinstance(variant, str))
    ):
        raise TypeError("Malformed platform fields")
    name = _canonical_platform(f"{os_name}/{arch}/{variant}" if variant else f"{os_name}/{arch}")
    if not _PLATFORM_RE.fullmatch(name):
        raise ValueError(f"Malformed platform descriptor: {name}")
    if not _DIGEST_RE.fullmatch(digest):
        raise ValueError(f"Malformed digest for platform: {name}")
    return name, digest


def platform_digests(index_path: Path, platforms: str) -> str:
    """Require exactly the requested platforms before returning any output."""
    raw_platforms = [_canonical_platform(item.strip()) for item in platforms.split(",")]
    if not raw_platforms or any(not _PLATFORM_RE.fullmatch(item) for item in raw_platforms):
        raise ValueError("Malformed platforms list")
    if len(raw_platforms) != len(set(raw_platforms)):
        raise ValueError("Duplicate platform requested")
    expected = set(raw_platforms)
    found: dict[str, str] = {}
    index = json.loads(index_path.read_text(encoding="utf-8"))
    if not isinstance(index, dict) or not isinstance(index.get("manifests"), list):
        raise TypeError("Malformed image index")
    for item in index["manifests"]:
        parsed = _parse_manifest_entry(item)
        if parsed is None:
            continue
        name, digest = parsed
        if name not in expected:
            raise ValueError(f"Unexpected platform in image index: {name}")
        if name in found:
            raise ValueError(f"Duplicate platform in image index: {name}")
        found[name] = digest
    missing = sorted(expected - set(found))
    if missing:
        raise ValueError(f"Image index is missing requested platform(s): {', '.join(missing)}")
    return "".join(f"{name}\t{digest}\n" for name, digest in sorted(found.items()))


def main(argv: Sequence[str] | None = None) -> int:
    """Validate a saved image index without registry access."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("index", type=Path, help="JSON output of buildx imagetools inspect --raw")
    parser.add_argument("platforms", help="Comma-separated OS/architecture[/variant] tuples")
    args = parser.parse_args(argv)
    try:
        output = platform_digests(args.index, args.platforms)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError) as error:
        sys.stderr.write(f"Error: {error}\n")
        return 1
    sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
