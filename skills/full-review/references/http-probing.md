---
name: http-probing
description: "Probe HTTP with xh, run hurl smoke checks, query DNS with doggo."
---

# HTTP & DNS Probing

Run bounded read-only HTTP probes with `xh` and repeatable smoke checks with `hurl`.

POST, PUT, PATCH, DELETE, uploads, and state-changing calls require explicit target and effect approval.

## Workflow

### 1. Probe headers first

- Always pass `--ignore-stdin` (non-TTY `xh` otherwise hangs ~300 s waiting on stdin, bypassing `--timeout`) and `--print=h` (piped `xh` omits headers by default).

```bash
xh --ignore-stdin --ignore-netrc --timeout 10 --print=h HEAD https://example.com/health
```

### 2. Bound response bodies to 64 KiB

- Pass `--print=hb` so status and headers stay visible when piped, capping output even if `Range` is ignored (write to a temp file when JSON parsing needs an un-truncated body).
- Check `Location` before passing `--follow` (which can forward credentials cross-origin).
- Inspect `${PIPESTATUS[0]}` (Bash) or `$pipestatus[1]` (Zsh or Fish) immediately because `head` masks `xh`'s 4xx/5xx exit code (exit `141` `SIGPIPE` is expected when `head -c` truncates a `> 64 KiB` `200 OK` body).

```bash
xh --ignore-stdin --ignore-netrc --timeout 10 --print=hb GET https://example.com/api Range:bytes=0-65535 | head -c 65536
```

### 3. Assert repeatable smoke checks with Hurl

- Pin `hurl` per project (`mise use --pin hurl`) for committed `.hurl` suites (use `xh` for ad-hoc probes outside `hurl`-pinned repos), and gate files with `hurlfmt --check <suite.hurl>` (`hurlfmt --in-place` when editing).

```bash
printf 'GET https://example.com/health\nHTTP 200\n[Asserts]\njsonpath "$.status" == "ok"\n' | hurl --test --max-time 10
```

### 4. Guard credentials

- Pass `--ignore-netrc` on unauthenticated calls (`xh` auto-sends matching `~/.netrc` entries), pass Hurl secrets via `HURL_SECRET_<name>` env vars from `with-secret` (or `--secrets-file` / `--secret`, never `--variable`), scope auth headers to the exact origin, and skip `--verbose`, `--debug`, `--curl`, and sessions around secrets.

## When the request fails before HTTP

- **DNS lookup via `doggo`**: Query `A` and `AAAA` separately (`--ipv4` sets resolver transport while `A` sets record type), recording NXDOMAIN, SERVFAIL, timeout, and TTL without sending private hostnames to public resolvers.
- **Domain auth checks**: Check `TXT` (SPF), `_dmarc.<domain>`, `<selector>._domainkey.<domain>` (DKIM), `CAA`, and `--do` (DNSSEC OK) plus `--ad` (Authenticated Data) during domain security audits.
- **TLS chains, mTLS, and JWT/JWKS via `step`**: Pin `smallstep/cli` per project (`mise use --pin step`) for certificate chains, mTLS, JWTs, or JWKS debugging without `openssl` pipelines, and never send private tokens to external hosts.
- **Never disable TLS (`--verify=no` or `--insecure`)**: Keep original SNI hostnames and leave trust stores and system resolvers unchanged during diagnosis.

```bash
# Query DNS records and DNSSEC flags:
doggo example.com. A --timeout=3s --json
doggo example.com. AAAA --timeout=3s --do --ad --json
# Inspect full TLS chain:
step certificate inspect --bundle https://example.com
# Probe mTLS endpoint with client cert and key:
xh --ignore-stdin --ignore-netrc --timeout 10 --cert client.pem --cert-key client.key --print=h HEAD https://example.com/health
# Inspect JWT offline via stdin (no argv secret) and verify against JWKS:
printf '%s' "$JWT" | step crypto jwt inspect --insecure
printf '%s' "$JWT" | step crypto jwt verify --jwks https://issuer.example.com/.well-known/jwks.json --iss https://issuer.example.com --aud api
```

## Gotchas

- **Multi-hop deadlines (`xh`)**: `xh`'s `--timeout` bounds one request including body reads, not full redirect or retry chains.
- **Multi-hop deadlines (`hurl`)**: Pass `--max-time` (and never `--location-trusted`) on `hurl`.
- **Skip `--session`**: It persists cookies and auth headers (`--session-read-only` only on approved synthetic fixtures).

## Documentation

- [xh](https://github.com/ducaale/xh)
- [Hurl manual](https://hurl.dev/docs/manual.html)
- [Doggo options](https://doggo.mrkaran.dev/docs/guide/reference/)
- [Smallstep CLI](https://smallstep.com/docs/step-cli/)
- [gws](../../gws/SKILL.md)
