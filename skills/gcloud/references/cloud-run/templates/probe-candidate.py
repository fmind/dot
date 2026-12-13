"""Verify a Cloud Run candidate URL on /health and /ready using an invoker ID token."""

from __future__ import annotations

import argparse
import contextlib
import http.client
import re
import shutil
import ssl
import subprocess
import sys
from collections.abc import Callable
from urllib.parse import urlsplit

_DNS_LABEL = r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?"
CANDIDATE_URL_PATTERN = re.compile(rf"^https://(?:{_DNS_LABEL}\.)+run\.app$")
CUSTOM_DOMAIN_URL_PATTERN = re.compile(rf"^https://(?:{_DNS_LABEL}\.)+[a-z]{{2,63}}$")
_FORBIDDEN_SUFFIXES = (".internal", ".local", ".localhost", ".arpa", ".home", ".lan")
MAX_RESPONSE_BYTES = 65_536
REQUEST_TIMEOUT_SECONDS = 10


def validate_candidate_url(url: str, *, allow_custom_domain: bool = False) -> str:
    """Validate that the candidate URL is a bare HTTPS Cloud Run (or allowed custom domain) origin."""
    pattern = CUSTOM_DOMAIN_URL_PATTERN if allow_custom_domain else CANDIDATE_URL_PATTERN
    host = urlsplit(url).netloc
    if not pattern.fullmatch(url) or len(host) > 253 or any(host.endswith(s) for s in _FORBIDDEN_SUFFIXES):
        expected = "a valid public HTTPS hostname origin" if allow_custom_domain else "a bare HTTPS *.run.app origin"
        raise ValueError(f"Candidate URL must be {expected}")
    return url


def fetch_identity_token(audience: str) -> str:
    """Request an OpenID Connect identity token for the candidate audience via gcloud."""
    gcloud = shutil.which("gcloud")
    if gcloud is None:
        raise RuntimeError("gcloud executable not found on PATH")
    result = subprocess.run(
        [gcloud, "auth", "print-identity-token", f"--audiences={audience}"],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    token = result.stdout.strip()
    if result.returncode != 0 or not token or any(ch.isspace() for ch in token):
        raise RuntimeError("Failed to obtain an identity token from gcloud")
    return token


def probe_endpoint(
    host: str,
    path: str,
    token: str | None,
    *,
    connection_factory: Callable[..., http.client.HTTPSConnection] = http.client.HTTPSConnection,
) -> int:
    """Send one non-redirecting HTTPS GET request (optional bearer token) and return the status code."""
    headers = {"Accept": "application/json", "Host": host, **({"Authorization": f"Bearer {token}"} if token else {})}
    conn = connection_factory(host, timeout=REQUEST_TIMEOUT_SECONDS, context=ssl.create_default_context())
    try:
        conn.request("GET", path, headers=headers)
        response = conn.getresponse()
        try:
            response.read(MAX_RESPONSE_BYTES)
        except TypeError:
            response.read()
        return response.status
    finally:
        with contextlib.suppress(OSError):
            conn.close()


def probe_candidate(
    url: str,
    *,
    check_unauth: bool = False,
    allow_custom_domain: bool = False,
    token_fetcher: Callable[[str], str] = fetch_identity_token,
    connection_factory: Callable[..., http.client.HTTPSConnection] = http.client.HTTPSConnection,
) -> None:
    """Verify optional unauthenticated 401/403 rejection plus authenticated /health and /ready HTTP 200."""
    origin = validate_candidate_url(url, allow_custom_domain=allow_custom_domain)
    host = urlsplit(origin).netloc
    if check_unauth:
        for route in ("/health", "/ready"):
            status = probe_endpoint(host, route, None, connection_factory=connection_factory)
            if status not in (401, 403):
                raise RuntimeError(f"Unauthenticated {route} returned HTTP {status}; expected 401 or 403")
    token = token_fetcher(origin)
    for route in ("/health", "/ready"):
        status = probe_endpoint(host, route, token, connection_factory=connection_factory)
        if status != 200:
            raise RuntimeError(f"Candidate route {route} returned HTTP {status}")


def main() -> int:
    """Parse CLI arguments and run authenticated Cloud Run candidate probes."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if hasattr(parser, "suggest_on_error"):
        parser.suggest_on_error = True
    parser.add_argument("url", help="Candidate Cloud Run tag URL (https://<tag>---<service>-<hash>.a.run.app)")
    parser.add_argument("--check-unauth", action="store_true", help="Assert unauthenticated probes return 401/403")
    parser.add_argument("--allow-custom-domain", action="store_true", help="Allow a verified public HTTPS hostname")
    args = parser.parse_args()
    try:
        probe_candidate(args.url, check_unauth=args.check_unauth, allow_custom_domain=args.allow_custom_domain)
    except (OSError, ValueError, RuntimeError, http.client.HTTPException, subprocess.SubprocessError) as error:
        sys.stderr.write(f"Error: {error}\n")
        return 1
    msg = (
        "Unauthenticated /health and /ready rejected (401/403); candidate /health and /ready returned HTTP 200.\n"
        if args.check_unauth
        else "Candidate /health and /ready probes returned HTTP 200.\n"
    )
    sys.stdout.write(msg)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
