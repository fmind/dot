// Command probe-candidate verifies a Cloud Run candidate URL on /health and /ready.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"time"
)

const (
	maxResponseBytes = 65_536
	maxTokenBytes    = 16_384
	requestTimeout   = 10 * time.Second
	tokenTimeout     = 30 * time.Second
	dnsLabel         = `[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?`
)

var (
	candidateURLRe    = regexp.MustCompile(`^https://(?:` + dnsLabel + `\.)+run\.app$`)
	customDomainURLRe = regexp.MustCompile(`^https://(?:` + dnsLabel + `\.)+[a-z]{2,63}$`)
	forbiddenSuffixes = []string{".internal", ".local", ".localhost", ".arpa", ".home", ".lan"}
	proxyEnvVars      = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"}
	forbiddenPrefixes = mustPrefixes(
		"0.0.0.0/8",
		"100.64.0.0/10",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"240.0.0.0/4",
		"255.255.255.255/32",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"2002::/16",
		"2001::/32",
		"2001:db8::/32",
		"fec0::/10",
		"::/96",
		"::ffff:0:0:0/96",
		"fd00:ec2::254/128",
		"100::/64",
	)
)

type probeConfig struct {
	audience          string
	token             string
	checkUnauth       bool
	allowCustomDomain bool
}

type probeDeps struct {
	lookup      func(context.Context, string) ([]netip.Addr, error)
	dialContext func(context.Context, string, string) (net.Conn, error)
	baseTLS     func(string) *tls.Config
	fetchToken  func(context.Context, string) (string, error)
	hasProxy    func() bool
}

func mustPrefixes(raws ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raws))
	for _, r := range raws {
		out = append(out, netip.MustParsePrefix(r))
	}
	return out
}

func validatePublicIP(raw string) (netip.Addr, error) {
	if strings.Contains(raw, "%") {
		return netip.Addr{}, errors.New("candidate custom domain must not resolve to scoped IPv6 addresses")
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Addr{}, errors.New("candidate custom domain resolved to an invalid address")
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() ||
		addr.IsPrivate() ||
		addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return netip.Addr{}, errors.New("candidate custom domain must resolve only to public global IP addresses")
	}
	for _, prefix := range forbiddenPrefixes {
		if prefix.Contains(addr) {
			return netip.Addr{}, errors.New("candidate custom domain must resolve only to public global IP addresses")
		}
	}
	return addr, nil
}

func resolveGlobalAddresses(ctx context.Context, host string, lookup func(context.Context, string) ([]netip.Addr, error)) ([]netip.Addr, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, context.Canceled
	}
	addrs, err := lookup(ctx, host)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			return nil, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("candidate custom domain DNS resolution timed out")
		}
		return nil, errors.New("candidate custom domain failed DNS resolution")
	}
	if len(addrs) == 0 {
		return nil, errors.New("candidate custom domain resolved to no addresses")
	}
	seen := make(map[netip.Addr]struct{}, len(addrs))
	out := make([]netip.Addr, 0, len(addrs))
	for _, rawAddr := range addrs {
		validated, err := validatePublicIP(rawAddr.String())
		if err != nil {
			return nil, err
		}
		if _, dup := seen[validated]; !dup {
			seen[validated] = struct{}{}
			out = append(out, validated)
		}
	}
	return out, nil
}

func validateCandidateOrigin(ctx context.Context, rawURL string, allowCustomDomain bool, lookup func(context.Context, string) ([]netip.Addr, error)) (origin, host string, pinned []netip.Addr, err error) {
	pattern := candidateURLRe
	expected := "a bare HTTPS *.run.app origin"
	if allowCustomDomain {
		pattern = customDomainURLRe
		expected = "a valid public HTTPS hostname origin"
	}
	parsed, parseErr := url.Parse(rawURL)
	if parseErr != nil || !pattern.MatchString(rawURL) || len(parsed.Host) > 253 {
		return "", "", nil, errors.New("Candidate URL must be " + expected)
	}
	host = parsed.Host
	for _, suffix := range forbiddenSuffixes {
		if strings.HasSuffix(host, suffix) {
			return "", "", nil, errors.New("Candidate URL must be " + expected)
		}
	}
	if allowCustomDomain {
		pinned, err = resolveGlobalAddresses(ctx, host, lookup)
		if err != nil {
			return "", "", nil, err
		}
	}
	return rawURL, host, pinned, nil
}

func validateToken(token string) (string, error) {
	if token == "" || len(token) > maxTokenBytes {
		return "", errors.New("expected a single non-empty identity token without control characters")
	}
	for i := range len(token) {
		b := token[i]
		if b <= 0x20 || b == 0x7f {
			return "", errors.New("expected a single non-empty identity token without control characters")
		}
	}
	return token, nil
}

func readTokenStdin(r io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxTokenBytes+1))
	if err != nil {
		return "", errors.New("failed to read identity token from stdin")
	}
	if len(raw) > maxTokenBytes {
		return "", fmt.Errorf("identity token on stdin exceeds %d bytes", maxTokenBytes)
	}
	return validateToken(strings.TrimSpace(string(raw)))
}

func hasAmbientProxy() bool {
	for _, key := range proxyEnvVars {
		if os.Getenv(key) != "" {
			return true
		}
	}
	return false
}

func fetchIdentityToken(ctx context.Context, audience, impersonateSA string) (string, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return "", context.Canceled
	}
	gcloud, err := exec.LookPath("gcloud")
	if err != nil {
		return "", errors.New("gcloud executable not found on PATH")
	}
	args := []string{"auth", "print-identity-token", "--audiences=" + audience}
	if impersonateSA != "" {
		if strings.ContainsAny(impersonateSA, " \t\r\n\f\v") {
			return "", errors.New("invalid impersonated service account")
		}
		args = append(args, "--impersonate-service-account="+impersonateSA)
	}
	cmdCtx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	//nolint:gosec // gcloud path comes from PATH lookup and args are validated separate argv items.
	cmd := exec.CommandContext(cmdCtx, gcloud, args...)
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			return "", context.Canceled
		}
		if errors.Is(cmdCtx.Err(), context.DeadlineExceeded) {
			return "", errors.New("gcloud auth print-identity-token timed out")
		}
		if ee, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", fmt.Errorf("gcloud auth print-identity-token failed (exit %d)", ee.ExitCode())
		}
		return "", errors.New("failed to obtain an identity token from gcloud")
	}
	tok, err := validateToken(strings.TrimSpace(string(out)))
	if err != nil {
		return "", errors.New("failed to obtain an identity token from gcloud")
	}
	return tok, nil
}

func classifyTransportError(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("probe request timed out")
	}
	if ne, ok := errors.AsType[net.Error](err); ok && ne.Timeout() {
		return errors.New("probe request timed out")
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return errors.New("probe TLS verification failed")
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); ok {
		return errors.New("probe TLS verification failed")
	}
	if _, ok := errors.AsType[x509.HostnameError](err); ok {
		return errors.New("probe TLS verification failed")
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return errors.New("probe DNS lookup failed")
	}
	return errors.New("probe transport failed")
}

func buildTransport(host string, pinned []netip.Addr, deps probeDeps) *http.Transport {
	dialFn := deps.dialContext
	if dialFn == nil {
		d := &net.Dialer{Timeout: requestTimeout}
		dialFn = d.DialContext
	}
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: host,
	}
	if deps.baseTLS != nil {
		tlsCfg = deps.baseTLS(host)
	}
	return &http.Transport{
		Proxy:                 nil,
		TLSHandshakeTimeout:   requestTimeout,
		ResponseHeaderTimeout: requestTimeout,
		DisableKeepAlives:     true,
		TLSClientConfig:       tlsCfg,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if len(pinned) == 0 {
				return dialFn(ctx, network, addr)
			}
			var lastErr error
			for _, ip := range pinned {
				conn, err := dialFn(ctx, network, net.JoinHostPort(ip.String(), "443"))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}

func probeEndpoint(ctx context.Context, client *http.Client, host, route, token string) (int, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return 0, context.Canceled
	}
	if token != "" {
		if _, err := validateToken(token); err != nil {
			return 0, err
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "https://"+host+route, http.NoBody)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Host = host
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, classifyTransportError(ctx, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			return 0, context.Canceled
		}
		return 0, errors.New("candidate response body read failed")
	}
	if len(body) > maxResponseBytes {
		return 0, fmt.Errorf("candidate response body exceeds %d bytes", maxResponseBytes)
	}
	if resp.ContentLength >= 0 && int64(len(body)) < resp.ContentLength {
		return 0, errors.New("candidate response body was truncated before Content-Length")
	}
	return resp.StatusCode, nil
}

func probeRoutes(ctx context.Context, client *http.Client, host string, routes []string, token string, unauth bool) error {
	for _, route := range routes {
		status, err := probeEndpoint(ctx, client, host, route, token)
		if err != nil {
			return err
		}
		if unauth && status != http.StatusUnauthorized && status != http.StatusForbidden {
			return fmt.Errorf("unauthenticated %s returned HTTP %d; expected 401 or 403", route, status)
		}
		if !unauth && status != http.StatusOK {
			return fmt.Errorf("candidate route %s returned HTTP %d", route, status)
		}
	}
	return nil
}

func probeCandidateWithDeps(ctx context.Context, rawURL string, cfg probeConfig, deps probeDeps) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	lookup := deps.lookup
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	hasProxy := deps.hasProxy
	if hasProxy == nil {
		hasProxy = hasAmbientProxy
	}
	if hasProxy() {
		return errors.New("refusing direct candidate probe while HTTP/HTTPS proxy variables are set")
	}
	origin, host, pinned, err := validateCandidateOrigin(ctx, rawURL, cfg.allowCustomDomain, lookup)
	if err != nil {
		return err
	}
	tokenAudience := origin
	if cfg.audience != "" {
		audOrigin, _, _, audErr := validateCandidateOrigin(ctx, cfg.audience, cfg.allowCustomDomain, lookup)
		if audErr != nil {
			return audErr
		}
		tokenAudience = audOrigin
	}
	client := &http.Client{
		Transport: buildTransport(host, pinned, deps),
		Timeout:   requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	routes := []string{"/health", "/ready"}
	if cfg.checkUnauth {
		if err := probeRoutes(ctx, client, host, routes, "", true); err != nil {
			return err
		}
	}
	bearer := cfg.token
	if bearer == "" {
		bearer, err = deps.fetchToken(ctx, tokenAudience)
		if err != nil {
			return err
		}
	}
	bearer, err = validateToken(bearer)
	if err != nil {
		return err
	}
	return probeRoutes(ctx, client, host, routes, bearer, false)
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("probe-candidate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	audience := fs.String("audience", "", "Canonical Cloud Run service URL used as ID-token audience")
	tokenStdin := fs.Bool("token-stdin", false, "Read the invoker ID token from stdin")
	impersonate := fs.String("impersonate-service-account", "", "Service account passed to gcloud auth print-identity-token")
	checkUnauth := fs.Bool("check-unauth", false, "Assert unauthenticated probes return 401/403")
	allowCustom := fs.Bool("allow-custom-domain", false, "Allow a verified public HTTPS hostname")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *tokenStdin && *impersonate != "" {
		_, _ = fmt.Fprintln(stderr, "Error: --token-stdin and --impersonate-service-account are mutually exclusive")
		return 2
	}
	pos := fs.Args()
	if len(pos) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: probe-candidate [flags] <candidate-url>")
		return 2
	}
	var suppliedToken string
	if *tokenStdin {
		tok, err := readTokenStdin(stdin)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		suppliedToken = tok
	}
	deps := probeDeps{
		fetchToken: func(c context.Context, aud string) (string, error) {
			return fetchIdentityToken(c, aud, *impersonate)
		},
	}
	err := probeCandidateWithDeps(ctx, pos[0], probeConfig{
		audience:          *audience,
		token:             suppliedToken,
		checkUnauth:       *checkUnauth,
		allowCustomDomain: *allowCustom,
	}, deps)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return 130
		}
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	if *checkUnauth {
		_, _ = fmt.Fprintln(stdout, "Unauthenticated /health and /ready rejected (401/403); candidate /health and /ready returned HTTP 200.")
	} else {
		_, _ = fmt.Fprintln(stdout, "Candidate /health and /ready probes returned HTTP 200.")
	}
	return 0
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
