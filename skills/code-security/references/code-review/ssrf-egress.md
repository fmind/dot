# SSRF-Safe Outbound HTTP Egress

URL parsing with `urllib.parse.urlsplit` never prevents Server-Side Request Forgery.

Attackers bypass string checks via DNS rebinding, redirects, mapped or translated IPv6, `%zone` literals, decimal or octal IPs, or ambient `HTTP_PROXY`.

## Controls for untrusted URLs

### Request validation

- **Validate scheme, port, and host**: Allow only `https` on port `443` unless contracted otherwise, reject userinfo like `user:pass@host`, and prefer an exact hostname allowlist.
- **Disable proxies and auto-redirects**: Set `trust_env=False` and `follow_redirects=False` on `httpx2` and `httpx` per [api-client](../../../python/references/api-client.md).
- **Re-validate redirects**: When redirects are required, validate every `Location` hop and cap hops at `<= 3`.
- **Bound time and bytes**: Enforce short timeouts, cap streamed bytes before decoding, and strip credentials on cross-origin calls.

### IP validation and DNS pinning

- **Do not trust `ip.is_global`**: Python marks `::/96`, `::ffff:0:0:0/96`, `fec0::/10`, and global-prefix `%zone` addresses as `is_global=True`.
- **Reject non-empty `scope_id`**: Unwrap `ip.ipv4_mapped`, then block `%zone` and RFC 6890 special ranges.
- Include RFC 1918, loopback, link-local, CGNAT `100.64.0.0/10`, NAT64 `64:ff9b::/96` and `64:ff9b:1::/48`, 6to4, Teredo, and metadata `169.254.169.254` and `fd00:ec2::254`.
- **Pin DNS in the dialer**: Validate resolved IPs in a custom `httpcore2` `connect_tcp` dialer on `transport._pool._network_backend` with `TLSv1_2` minimum so SNI and cert checks stay intact.
- **Go dialer**: Enforce the same `net/netip` checks (`Unmap()`, zone, RFC 6890, metadata) inside a custom `http.Transport.DialContext` returning the pinned IP connection.
- **Test fail-closed**: Assert private, loopback, and IPv6-mapped targets are rejected.

### Egress proxy alternative

- **Isolate untrusted fetches**: Route fetches through an L3/L4 proxy enforcing the same RFC 6890 and metadata blocklist above.

## Documentation

- [OWASP SSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html)
- [RFC 6890 Special-Purpose IP Registries](https://www.rfc-editor.org/info/rfc6890/)
