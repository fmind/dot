---
name: http-probing
description: "Probe HTTP/DNS with xh, hurl, and doggo, benchmark with hyperfine and oha, and trace ports/processes with witr."
---

# HTTP/DNS Probing, Benchmarking & Port Tracing

Run read-only HTTP probes with `xh`, repeatable checks with `hurl`, DNS checks with `doggo`, benchmarks with `hyperfine` and `oha`, and port/process forensics with `witr`.

State-changing calls or load tests against non-local targets require explicit approval.

## HTTP probing (`xh` and `hurl`)

- **Bound `xh` reads**: Pass `--ignore-stdin` (non-TTY `xh` otherwise hangs ~300 s) and `--ignore-netrc` (blocks ambient `~/.netrc`).
- **Explicit `xh` output**: Pass `--print=h` or `--print=hb` because piped `xh` omits headers.
- **Check redirects**: Inspect `Location` before `--follow` because it can leak credentials cross-origin.
- **Check pipe status**: Inspect `${PIPESTATUS[0]}` or `$pipestatus[1]` when piping to `head`.
- **Repeatable suites (`hurl`)**: Prefer `.hurl` over custom Go or Python probe CLIs, locking `hurl` in `mise.toml`, checking via `hurlfmt --check --`, and bounding with `--connect-timeout 5 --max-time 10` (both default to 300 s, never `--location-trusted`).
- **`hurl` secrets & JSONPath**: Pass secrets via `HURL_SECRET_<name>` (never `--variable`), and double-escape regex backslashes (`\\\\s`) inside quoted JSONPath `match()` filters.

```bash
xh --ignore-stdin --ignore-netrc --timeout 10 --print=h HEAD http://127.0.0.1:8080/health
xh --ignore-stdin --ignore-netrc --timeout 10 --print=hb GET https://example.com/api Range:bytes=0-65535 | head -c 65536
printf 'GET http://127.0.0.1:8080/health\nHTTP 200\n[Asserts]\njsonpath "$.status" == "ok"\n' | hurl --test --connect-timeout 5 --max-time 10
```

## Benchmarking (`hyperfine` and `oha`)

- **Ephemeral or project-pinned**: `hyperfine` and `oha` are not installed globally, so run them via `mise x hyperfine -- ...` / `mise x oha -- ...` or pin per project when recurring.
- **Statistical discipline**: Measure against a same-session baseline with at least 3 warmups and 10 runs (or 30 s HTTP load).
- **Cold vs steady state**: Measure cold starts and steady-state latency separately.
- **`hyperfine` shell-less default**: Pass `-S` or `--shell=bash` for pipes, globs, or `$VAR`, and use `--env NAME=value` instead of inline env prefixes.
- **`oha` exit codes**: Inspect `statusCodeDistribution` in JSON because `4xx`/`5xx`/`3xx` still exit `0`, pairing `--latency-correction` with `-q`.

```bash
hyperfine --warmup 3 --runs 10 'old-cmd' 'new-cmd'
oha --no-tui -z 30s -c 50 -q 100 --latency-correction --output-format json -o oha.json http://127.0.0.1:8080/health
```

## DNS probing (`doggo`)

- **Structured, bounded reads**: Pass `-J` (`--json`), `--timeout 5s`, and `--color=false` for parseable DNS checks, using `-A` (`--authoritative`) or `--trace` to verify delegation.
- **Encrypted resolvers**: Query explicit DoH (`@https://dns.google/dns-query`) or DoT (`@tls://1.1.1.1`) endpoints to bypass stale local caches.
- **Globalping privacy**: Skip `--gp-from` unless external multi-region probing is explicitly requested because it routes queries through the third-party Globalping API.
- **Numeric hostnames**: Pass `--query=<name>` for numeric single-label names because bare decimals parse as DNS record type numbers.

```bash
doggo example.com TXT @https://dns.google/dns-query -J --timeout 5s --color=false
doggo example.com MX --authoritative --timeout 5s -J --color=false
```

## Stuck ports & process origin (`witr`)

- Use `witr --json` to trace a port, process, container, or file back to what started it instead of chaining `ps`, `lsof`, and `docker ps`.
- Treat exit code `1` as found with warnings (exit `>= 2` indicates failure or not found).

```bash
witr --port 8080 --json
witr all --listening --json
```
