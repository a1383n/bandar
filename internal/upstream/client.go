package upstream

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Only fixed diagnostics and OS error codes are safe to log.
type failure string

func (f failure) Error() string      { return string(f) }
func (f failure) SafeReason() string { return string(f) }

func Client(allowPrivate bool, maxConnections int) *http.Client {
	return ClientWithProxy(allowPrivate, maxConnections, nil, nil)
}

func ClientWithProxy(allowPrivate bool, maxConnections int, proxy *url.URL, excluded []string) *http.Client {
	dialer := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := permittedIPs(ctx, host, allowPrivate)
		if err != nil {
			return nil, err
		}
		var last error
		for _, ip := range ips {
			conn, e := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if e == nil {
				return conn, nil
			}
			last = e
		}
		// Keep exhausted direct dials ineligible for stale fallback.
		var code syscall.Errno
		if errors.As(last, &code) {
			return nil, failure("upstream dial failed: " + code.Error())
		}
		if errors.Is(last, context.DeadlineExceeded) {
			return nil, failure("upstream dial timed out")
		}
		return nil, failure("no reachable permitted upstream address")
	}
	direct := &http.Transport{
		DialContext: dial, ForceAttemptHTTP2: true, MaxIdleConns: maxConnections,
		MaxIdleConnsPerHost: maxConnections, MaxConnsPerHost: maxConnections,
		IdleConnTimeout: 90 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second, MaxResponseHeaderBytes: 64 << 10, DisableCompression: true,
	}
	var transport http.RoundTripper = direct
	if proxy != nil {
		proxied := direct.Clone()
		proxied.Proxy = http.ProxyURL(proxy)
		// The operator explicitly authorizes dialing this infrastructure endpoint.
		proxied.DialContext = dialer.DialContext
		transport = &proxyTransport{direct: direct, proxied: proxied, excluded: excluded, allowPrivate: allowPrivate}
	}
	return &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		first := via[0].URL
		if len(via) >= 5 || req.URL.Scheme != first.Scheme || req.URL.Host != first.Host || req.URL.User != nil {
			return failure("upstream redirect violates origin policy")
		}
		return nil
	}}
}

type proxyTransport struct {
	direct, proxied *http.Transport
	excluded        []string
	allowPrivate    bool
}

func (p *proxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := strings.TrimSuffix(strings.ToLower(req.URL.Hostname()), ".")
	for _, domain := range p.excluded {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return p.direct.RoundTrip(req)
		}
	}
	// The proxy also resolves the origin. It must enforce an equivalent outbound
	// address policy because only it can check the ultimate destination IP.
	if !p.allowPrivate {
		if _, err := permittedIPs(req.Context(), host, false); err != nil {
			return nil, err
		}
	}
	return p.proxied.RoundTrip(req)
}

func (p *proxyTransport) CloseIdleConnections() {
	p.direct.CloseIdleConnections()
	p.proxied.CloseIdleConnections()
}

func permittedIPs(ctx context.Context, host string, allowPrivate bool) ([]netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	permitted := ips[:0]
	for _, address := range ips {
		ip := address.Unmap()
		if allowPrivate || ip.IsGlobalUnicast() && !ip.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
			permitted = append(permitted, ip)
		}
	}
	if len(permitted) == 0 {
		return nil, failure("no permitted upstream address")
	}
	return permitted, nil
}
