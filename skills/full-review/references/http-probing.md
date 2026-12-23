---
name: http-probing
description: "Probe HTTP with xh, run hurl smoke checks, query DNS with doggo."
---

# HTTP & DNS Probing

Run bounded read-only HTTP probes with `xh` and repeatable smoke checks with `hurl`. State-changing calls require explicit target and effect approval.

## Workflow

### 1. Probe headers and bounded bodies

- Pass `--ignore-stdin` (non-TTY `xh` otherwise hangs ~300 s waiting on stdin) and `--print=h` or `--print=hb` (piped `xh` omits headers by default).
- Check `Location` before `--follow` (can leak credentials cross-origin) and inspect `${PIPESTATUS[0]}` or `$pipestatus[1]` because `head` masks HTTP errors (`141` is expected when `head -c` truncates).

```bash
xh --ignore-stdin --ignore-netrc --timeout 10 --print=h HEAD https://example.com/health
xh --ignore-stdin --ignore-netrc --timeout 10 --print=hb GET https://example.com/api Range:bytes=0-65535 | head -c 65536
```

### 2. Assert repeatable checks with Hurl

- Pin `hurl` per project (`mise use --pin hurl`) for committed `.hurl` suites.
- Validate files with `hurlfmt --check <suite.hurl>` (`--in-place` when editing).

```bash
printf 'GET https://example.com/health\nHTTP 200\n[Asserts]\njsonpath "$.status" == "ok"\n' | hurl --test --max-time 10
```

### 3. Guard credentials

- Pass `--ignore-netrc` on unauthenticated calls (`xh` auto-sends matching `~/.netrc` entries).
- Pass Hurl secrets via `HURL_SECRET_<name>` from `with-secret` (never `--variable`) and scope auth headers to the exact origin.
- Skip `--verbose`, `--debug`, `--curl`, and persistent `--session` around secrets.

## When the request fails before HTTP

### DNS (`doggo`)

- Query `A` and `AAAA` separately (`--ipv4` sets transport, `A` sets record type) without sending private hostnames to public resolvers.
- For domain audits, check `TXT` (SPF), `_dmarc.<domain>`, `<selector>._domainkey.<domain>`, `CAA`, and `--do --ad`.

### TLS and JWT (`step`)

- Pin `smallstep/cli` per project (`mise use --pin step`) and never pass `--verify=no` or send private tokens externally.
- `step crypto jwt inspect --insecure` skips signature verification offline with zero network calls.

```bash
doggo example.com. A --timeout=3s --json
doggo example.com. AAAA --timeout=3s --do --ad --json
step certificate inspect --bundle https://example.com
printf '%s' "$JWT" | step crypto jwt inspect --insecure
printf '%s' "$JWT" | step crypto jwt verify --jwks https://issuer.example.com/.well-known/jwks.json --iss https://issuer.example.com --aud api
```

## Gotchas

- **Multi-hop deadlines**: `xh`'s `--timeout` covers one request, while `hurl` uses `--max-time` (never `--location-trusted`).

## Documentation

- [xh](https://github.com/ducaale/xh)
- [Hurl manual](https://hurl.dev/docs/manual.html)
- [Doggo options](https://doggo.mrkaran.dev/docs/guide/reference/)
- [Smallstep CLI](https://smallstep.com/docs/step-cli/)
