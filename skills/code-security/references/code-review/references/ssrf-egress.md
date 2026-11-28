# SSRF-Safe Outbound HTTP Egress

URL parsing (`urllib.parse.urlsplit`) never prevents Server-Side Request Forgery (SSRF): attackers bypass string checks via DNS rebinding (TTL `0` to `169.254.169.254`/`127.0.0.1`), HTTP `30x` redirects, IPv4-mapped/compatible/translated IPv6 (`::ffff:169.254.169.254`, `::169.254.169.254`, `::ffff:0:127.0.0.1`), scoped `%zone` literals, decimal/octal IPs, or ambient `HTTP_PROXY`.

## Controls for Untrusted or User-Influenced URLs

1. **Validate scheme, port, and host**: allow only `https` on port `443` (unless contracted otherwise), reject userinfo (`user:pass@host`), and prefer an exact hostname allowlist when destinations are known.
1. **Disable proxies and auto-redirects**: set `trust_env=False` and `follow_redirects=False` on `httpx2` / `httpx` ([api-client](../../../../python/references/api-client/GUIDE.md)); if redirects are needed, re-validate every `Location` hop (`<=3` hops).
1. **Reject non-global IPs and pin DNS in the TCP dialer**: never trust `ip.is_global` alone (CPython 3.14 still marks `::/96`, `::ffff:0:0:0/96`, `fec0::/10`, and `%zone` global; pre-3.12.4 misses CGNAT/NAT64/6to4/Teredo), and never resolve DNS separately from the socket dial. Validate every answer inside a custom `httpcore2.AnyIOBackend` (async) or `httpcore2.SyncBackend` (sync) dialer (or `httpcore` on legacy `httpx`) while keeping `httpx2`'s OS `truststore` TLS context, `Host`, SNI, and cert verification intact:

   ```python
   import ipaddress, socket, ssl, time
   from collections.abc import Iterable
   import anyio, httpcore2, httpx2

   _BLOCKED_V4 = tuple(
       ipaddress.ip_network(c)
       for c in ("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4")
   )
   _BLOCKED_V6 = tuple(
       ipaddress.ip_network(c)
       for c in (
           "::/96", "::ffff:0:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48",
           "2001::/23", "2002::/16", "3fff::/20", "5f00::/16", "fec0::/10",
       )
   )


   def assert_public_ip(raw_ip: str) -> ipaddress.IPv4Address | ipaddress.IPv6Address:
       ip = ipaddress.ip_address(raw_ip)
       if isinstance(ip, ipaddress.IPv6Address):
           if ip.scope_id is not None:
               raise ValueError(f"Scoped IPv6 refused: {ip}")
           if ip.ipv4_mapped is not None:
               return assert_public_ip(str(ip.ipv4_mapped))
           if ip.sixtofour is not None:
               assert_public_ip(str(ip.sixtofour))
           if ip.teredo is not None:
               assert_public_ip(str(ip.teredo[0]))
               assert_public_ip(str(ip.teredo[1]))
           if ip.is_site_local or any(ip in n for n in _BLOCKED_V6):
               raise ValueError(f"Non-public IPv6 refused: {ip}")
       elif any(ip in n for n in _BLOCKED_V4):
           raise ValueError(f"Non-public IPv4 refused: {ip}")
       if not ip.is_global or any((ip.is_private, ip.is_loopback, ip.is_link_local, ip.is_multicast, ip.is_reserved, ip.is_unspecified)):
           raise ValueError(f"Non-public egress refused: {ip}")
       return ip


   def _resolve_public_ips(host: str, port: int) -> list[str]:
       infos = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM, proto=socket.IPPROTO_TCP)
       if not infos:
           raise ValueError(f"No DNS records for {host}")
       return list(dict.fromkeys(str(assert_public_ip(str(i[4][0]))) for i in infos))


   class PublicOnlyAsyncBackend(httpcore2.AnyIOBackend):
       async def connect_tcp(
           self, host: str, port: int, timeout: float | None = None,
           local_address: str | None = None, socket_options: Iterable[tuple[int, int, int]] | None = None,
       ) -> httpcore2.AsyncNetworkStream:
           ips = await anyio.to_thread.run_sync(_resolve_public_ips, host, port)
           deadline = None if timeout is None else time.monotonic() + timeout
           last_err: Exception | None = None
           for ip in ips:
               rem = None if deadline is None else max(0.05, deadline - time.monotonic())
               try:
                   return await super().connect_tcp(ip, port, timeout=rem, local_address=local_address, socket_options=socket_options)
               except (OSError, httpcore2.ConnectError, httpcore2.ConnectTimeout) as err:
                   last_err = err
                   if deadline is not None and time.monotonic() >= deadline:
                       break
           raise last_err or httpcore2.ConnectError(f"Connect failed for {host}")


   def build_ssrf_safe_async_client() -> httpx2.AsyncClient:
       transport = httpx2.AsyncHTTPTransport(verify=True, trust_env=False)
       assert transport._pool._ssl_context is not None
       transport._pool._ssl_context.minimum_version = ssl.TLSVersion.TLSv1_2
       transport._pool._network_backend = PublicOnlyAsyncBackend()
       return httpx2.AsyncClient(
           transport=transport, trust_env=False, follow_redirects=False, timeout=httpx2.Timeout(5.0, read=10.0)
       )
   ```

   For sync `httpx2.Client`, subclass `httpcore2.SyncBackend`, create `httpx2.HTTPTransport(verify=True, trust_env=False)`, set `minimum_version = TLSv1_2`, and replace `transport._pool._network_backend`. Pin `httpx2`/`httpcore2` in `uv.lock` and test that private/loopback/IPv6-compat targets fail closed.
1. **Or use a dedicated egress proxy**: route untrusted fetches through an L3/L4 proxy blocking RFC 1918, loopback, link-local (`169.254.0.0/16`, `fe80::/10`), CGNAT (`100.64.0.0/10`), NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`), and metadata (`169.254.169.254`, `fd00:ec2::254`).
1. **Bound time and bytes**: enforce short timeouts, cap streamed bytes before decoding, and strip credentials on cross-origin calls.

## Documentation

- [OWASP SSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Server_Side_Request_Forgery_Prevention_Cheat_Sheet.html) · [RFC 6890 Special-Purpose IP Registries](https://www.rfc-editor.org/info/rfc6890/)
