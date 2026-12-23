"""Verify a Cloud Run candidate URL on /health and /ready using an invoker ID token."""

from __future__ import annotations

import argparse
import contextlib
import functools
import http.client
import ipaddress
import re
import shutil
import socket
import ssl
import subprocess
import sys
import urllib.request
from collections.abc import Callable, Sequence
from urllib.parse import urlsplit

_DNS_LABEL = r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?"
CANDIDATE_URL_PATTERN = re.compile(rf"^https://(?:{_DNS_LABEL}\.)+run\.app$")
CUSTOM_DOMAIN_URL_PATTERN = re.compile(rf"^https://(?:{_DNS_LABEL}\.)+[a-z]{{2,63}}$")
_FORBIDDEN_SUFFIXES = (".internal", ".local", ".localhost", ".arpa", ".home", ".lan")
MAX_RESPONSE_BYTES = 65_536
MAX_TOKEN_BYTES = 16_384
REQUEST_TIMEOUT_SECONDS = 10


def _validate_global_addresses(host: str) -> None:
    try:
        infos = socket.getaddrinfo(host, 443, type=socket.SOCK_STREAM)
    except socket.gaierror as error:
        raise ValueError("Candidate custom domain failed DNS resolution") from error
    if not infos:
        raise ValueError("Candidate custom domain resolved to no addresses")
    for info in infos:
        raw_ip = info[4][0]
        if not isinstance(raw_ip, str):
            raise TypeError("Candidate custom domain resolved to an invalid address")
        addr = ipaddress.ip_address(raw_ip.split("%", 1)[0])
        if not addr.is_global:
            raise ValueError("Candidate custom domain must resolve only to public global IP addresses")


def validate_candidate_url(url: str, *, allow_custom_domain: bool = False) -> str:
    """Validate that the candidate URL is a bare HTTPS Cloud Run (or allowed custom domain) origin."""
    pattern = CUSTOM_DOMAIN_URL_PATTERN if allow_custom_domain else CANDIDATE_URL_PATTERN
    host = urlsplit(url).netloc
    if not pattern.fullmatch(url) or len(host) > 253 or any(host.endswith(s) for s in _FORBIDDEN_SUFFIXES):
        expected = "a valid public HTTPS hostname origin" if allow_custom_domain else "a bare HTTPS *.run.app origin"
        raise ValueError(f"Candidate URL must be {expected}")
    if allow_custom_domain:
        _validate_global_addresses(host)
    return url


def _validate_token(token: str) -> str:
    if not token or len(token) > MAX_TOKEN_BYTES or any(ord(ch) <= 0x20 or ord(ch) == 0x7F for ch in token):
        raise ValueError("Expected a single non-empty identity token without control characters")
    return token


def fetch_identity_token(audience: str, *, impersonate_service_account: str | None = None) -> str:
    """Request an OpenID Connect identity token for the candidate audience via gcloud."""
    gcloud = shutil.which("gcloud")
    if gcloud is None:
        raise RuntimeError("gcloud executable not found on PATH")
    cmd = [gcloud, "auth", "print-identity-token", f"--audiences={audience}"]
    if impersonate_service_account:
        if any(ch.isspace() for ch in impersonate_service_account):
            raise ValueError("Invalid impersonated service account")
        cmd.append(f"--impersonate-service-account={impersonate_service_account}")
    result = subprocess.run(
        cmd,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=30,
        check=False,
    )
    if result.returncode != 0:
        raise RuntimeError("Failed to obtain an identity token from gcloud")
    try:
        return _validate_token(result.stdout.strip())
    except ValueError as error:
        raise RuntimeError("Failed to obtain an identity token from gcloud") from error


def _read_token_stdin() -> str:
    raw = sys.stdin.read(MAX_TOKEN_BYTES + 1)
    if len(raw) > MAX_TOKEN_BYTES:
        raise ValueError(f"Identity token on stdin exceeds {MAX_TOKEN_BYTES} bytes")
    return _validate_token(raw.strip())


def probe_endpoint(
    host: str,
    path: str,
    token: str | None,
    *,
    connection_factory: Callable[..., http.client.HTTPSConnection] = http.client.HTTPSConnection,
) -> int:
    """Send one non-redirecting HTTPS GET request (optional bearer token) and return the status code."""
    if token is not None:
        _validate_token(token)
    if connection_factory is http.client.HTTPSConnection and urllib.request.getproxies():
        raise RuntimeError("Refusing direct candidate probe while HTTP/HTTPS proxy variables are set")
    headers = {"Accept": "application/json", "Host": host, **({"Authorization": f"Bearer {token}"} if token else {})}
    conn = connection_factory(host, timeout=REQUEST_TIMEOUT_SECONDS, context=ssl.create_default_context())
    try:
        conn.request("GET", path, headers=headers)
        response = conn.getresponse()
        expected_length = getattr(response, "length", None)
        body = response.read(MAX_RESPONSE_BYTES + 1)
        if len(body) > MAX_RESPONSE_BYTES:
            raise RuntimeError(f"Candidate response body exceeds {MAX_RESPONSE_BYTES} bytes")
        remaining = getattr(response, "length", None)
        if (isinstance(expected_length, int) and len(body) < expected_length) or (
            isinstance(remaining, int) and remaining > 0
        ):
            raise RuntimeError("Candidate response body was truncated before Content-Length")
        return response.status
    finally:
        with contextlib.suppress(OSError):
            conn.close()


def probe_candidate(  # noqa: PLR0913 - public keyword-only probe API
    url: str,
    *,
    audience: str | None = None,
    token: str | None = None,
    check_unauth: bool = False,
    allow_custom_domain: bool = False,
    token_fetcher: Callable[[str], str] = fetch_identity_token,
    connection_factory: Callable[..., http.client.HTTPSConnection] = http.client.HTTPSConnection,
) -> None:
    """Verify optional unauthenticated 401/403 rejection plus authenticated /health and /ready HTTP 200."""
    origin = validate_candidate_url(url, allow_custom_domain=allow_custom_domain)
    token_audience = (
        validate_candidate_url(audience, allow_custom_domain=allow_custom_domain) if audience is not None else origin
    )
    host = urlsplit(origin).netloc
    if check_unauth:
        for route in ("/health", "/ready"):
            status = probe_endpoint(host, route, None, connection_factory=connection_factory)
            if status not in (401, 403):
                raise RuntimeError(f"Unauthenticated {route} returned HTTP {status}; expected 401 or 403")
    bearer = _validate_token(token) if token is not None else token_fetcher(token_audience)
    for route in ("/health", "/ready"):
        status = probe_endpoint(host, route, bearer, connection_factory=connection_factory)
        if status != 200:
            raise RuntimeError(f"Candidate route {route} returned HTTP {status}")


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and run authenticated Cloud Run candidate probes."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("url", help="Candidate Cloud Run tag URL (https://<tag>---<service>-<hash>.a.run.app)")
    parser.add_argument("--audience", default=None, help="Canonical Cloud Run service URL used as ID-token audience")
    auth_group = parser.add_mutually_exclusive_group()
    auth_group.add_argument("--token-stdin", action="store_true", help="Read the invoker ID token from stdin")
    auth_group.add_argument(
        "--impersonate-service-account",
        default=None,
        help="Service account passed to gcloud auth print-identity-token",
    )
    parser.add_argument("--check-unauth", action="store_true", help="Assert unauthenticated probes return 401/403")
    parser.add_argument("--allow-custom-domain", action="store_true", help="Allow a verified public HTTPS hostname")
    args = parser.parse_args(argv)
    try:
        supplied_token = _read_token_stdin() if args.token_stdin else None
        fetcher = (
            functools.partial(fetch_identity_token, impersonate_service_account=args.impersonate_service_account)
            if args.impersonate_service_account
            else fetch_identity_token
        )
        probe_candidate(
            args.url,
            audience=args.audience,
            token=supplied_token,
            check_unauth=args.check_unauth,
            allow_custom_domain=args.allow_custom_domain,
            token_fetcher=fetcher,
        )
    except KeyboardInterrupt:
        return 130
    except (http.client.HTTPException, subprocess.SubprocessError) as error:
        sys.stderr.write(f"Error: Probe transport or token command failed ({type(error).__name__}).\n")
        return 1
    except (OSError, TypeError, ValueError, RuntimeError) as error:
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
