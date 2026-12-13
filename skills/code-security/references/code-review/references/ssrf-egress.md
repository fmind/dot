# SSRF-Safe Outbound HTTP Egress

URL parsing (`urllib.parse.urlsplit`) never prevents Server-Side Request Forgery (SSRF): attackers bypass string checks via DNS rebinding (TTL `0` to `169.254.169.254`/`127.0.0.1`), HTTP `30x` redirects, IPv4-mapped/compatible/translated IPv6 (`::ffff:169.254.169.254`, `::169.254.169.254`, `::ffff:0:127.0.0.1`), scoped `%zone` literals, decimal/octal IPs, or ambient `HTTP_PROXY`.

## Controls for Untrusted or User-Influenced URLs

1. **Validate scheme, port, and host**: allow only `https` on port `443` (unless contracted otherwise), reject userinfo (`user:pass@host`), and prefer an exact hostname allowlist when destinations are known.
1. **Disable proxies and auto-redirects**: set `trust_env=False` and `follow_redirects=False` on `httpx2` / `httpx` ([api-client](../../../../python/references/api-client/GUIDE.md)). If redirects are needed, re-validate every `Location` hop (`<= 3` hops).
1. **Reject non-global IPs and pin DNS in the TCP dialer**:
   - Never trust `ip.is_global` alone because CPython 3.14 still marks `::/96`, `::ffff:0:0:0/96`, `fec0::/10`, and `%zone` global.
   - Block RFC 6890 special ranges including `100.64.0.0/10`, NAT64 `64:ff9b::/96`, 6to4, and Teredo, and unwrap `ip.ipv4_mapped`.
   - Validate resolved IPs inside a custom `httpcore2` `connect_tcp` dialer on `transport._pool._network_backend` (`TLSv1_2` minimum) so SNI and cert checks stay intact, and test that private/loopback/IPv6-mapped targets fail closed.
1. **Or use a dedicated egress proxy**: route untrusted fetches through an L3/L4 proxy blocking RFC 1918, loopback, link-local (`169.254.0.0/16`, `fe80::/10`), CGNAT (`100.64.0.0/10`), NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`), and metadata (`169.254.169.254`, `fd00:ec2::254`).
1. **Bound time and bytes**: enforce short timeouts, cap streamed bytes before decoding, and strip credentials on cross-origin calls.

## Documentation

- [OWASP SSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) · [RFC 6890 Special-Purpose IP Registries](https://www.rfc-editor.org/info/rfc6890/)
