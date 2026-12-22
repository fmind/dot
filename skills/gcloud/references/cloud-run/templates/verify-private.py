"""Verify Cloud Run Invoker IAM and saved service/project IAM policy responses."""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from urllib.parse import urlsplit

_REVISION_RE = re.compile(r"^[a-z0-9-]+$")
_RUN_URL_RE = re.compile(r"^https://(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+run\.app$")


def _verify_policy(path: Path) -> None:
    policy = json.loads(path.read_text(encoding="utf-8"))
    has_policy_marker = isinstance(policy, dict) and (
        "bindings" in policy or (isinstance(policy.get("etag"), str) and bool(policy["etag"]))
    )
    bindings = policy.get("bindings", []) if isinstance(policy, dict) else None
    if not isinstance(policy, dict) or "error" in policy or not has_policy_marker or not isinstance(bindings, list):
        raise SystemExit("Invalid invocation policy response")
    for binding in bindings:
        if not isinstance(binding, dict):
            raise TypeError("Invalid IAM binding")
        members = binding["members"]
        if not isinstance(members, list) or any(not isinstance(member, str) for member in members):
            raise SystemExit("Invalid IAM members")
        normalized = {member.strip().lower() for member in members}
        if {"allusers", "allauthenticatedusers"}.intersection(normalized):
            raise SystemExit("Broad access remains in service or project IAM policy")


def verify_private(root: Path, service_name: str) -> None:
    """Reject disabled Invoker IAM checks and every broad service/project grant."""
    service = json.loads((root / "service.json").read_text(encoding="utf-8"))
    if not isinstance(service, dict) or "error" in service or not isinstance(service.get("metadata"), dict):
        raise TypeError("Invalid service response")
    if service.get("kind") is not None and service.get("kind") != "Service":
        raise SystemExit("Unexpected service resource kind")
    if service.get("invokerIamDisabled") not in (None, False):
        raise SystemExit("Cloud Run Invoker IAM check is disabled or invalid")
    metadata = service["metadata"]
    annotations = metadata.get("annotations")
    if annotations is not None and not isinstance(annotations, dict):
        raise TypeError("Invalid service annotations")
    if metadata["name"] != service_name:
        raise SystemExit("Cloud Run service name does not match expected service")
    if (annotations or {}).get("run.googleapis.com/invoker-iam-disabled", "false") != "false":
        raise SystemExit("Cloud Run Invoker IAM check is not confirmed enabled")
    for filename in ("service-iam.json", "project-iam.json"):
        _verify_policy(root / filename)


def resolve_candidate(root: Path, tag: str) -> dict[str, str]:
    """Validate and return revision, candidate URL, and canonical service URL for tag."""
    if not tag.strip():
        raise ValueError("Candidate traffic tag must not be empty")
    service = json.loads((root / "service.json").read_text(encoding="utf-8"))
    if not isinstance(service, dict) or "error" in service or not isinstance(service.get("status"), dict):
        raise TypeError("Invalid service response")
    if service.get("kind") is not None and service.get("kind") != "Service":
        raise SystemExit("Unexpected service resource kind")
    status = service["status"]
    traffic = status.get("traffic")
    if not isinstance(traffic, list):
        raise TypeError("Invalid service traffic list")
    routes = [entry for entry in traffic if isinstance(entry, dict) and entry.get("tag") == tag]
    if len(routes) != 1:
        raise SystemExit(f"Expected one {tag!r} traffic tag, found {len(routes)}")
    service_url = status.get("url")
    revision = routes[0].get("revisionName")
    url = routes[0].get("url")
    if (
        not isinstance(revision, str)
        or not isinstance(url, str)
        or not isinstance(service_url, str)
        or not _REVISION_RE.fullmatch(revision)
        or not _RUN_URL_RE.fullmatch(url)
        or not _RUN_URL_RE.fullmatch(service_url)
        or len(urlsplit(url).netloc) > 253
        or len(urlsplit(service_url).netloc) > 253
    ):
        raise SystemExit("Unexpected candidate revision, URL, or service URL")
    return {"revision": revision, "url": url, "service_url": service_url}


def main() -> None:
    """Check saved JSON responses without making cloud requests."""
    # Enable suggest_on_error=True on Python 3.14+ while keeping Python 3.10+ compatibility.
    parser = argparse.ArgumentParser(
        description=__doc__,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument(
        "--resolve-candidate",
        metavar="TAG",
        help="Resolve revision, url, and service_url for the named traffic tag from service.json",
    )
    parser.add_argument(
        "responses", type=Path, help="Directory containing service.json, service-iam.json, project-iam.json"
    )
    parser.add_argument("service", nargs="?", help="Expected Cloud Run service name")
    args = parser.parse_args()
    if args.resolve_candidate is not None:
        try:
            values = resolve_candidate(args.responses, args.resolve_candidate)
        except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError) as error:
            raise SystemExit("Cannot read or validate the candidate route response") from error
        for key, value in values.items():
            sys.stdout.write(f"{key}={value}\n")
        return
    if not args.service:
        parser.error("the following arguments are required: service")
    try:
        verify_private(args.responses, args.service)
    except (OSError, ValueError, KeyError, TypeError, AttributeError, RecursionError) as error:
        raise SystemExit("Cannot read or validate the private-invocation responses") from error
    sys.stdout.write("Invoker IAM check enabled; service and project policies contain no broad principals.\n")


if __name__ == "__main__":
    main()
