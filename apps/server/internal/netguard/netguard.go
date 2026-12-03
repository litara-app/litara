// Package netguard builds HTTP clients that contact only public internet addresses (ADR-0086, ADR-0126). The address
// check runs when a connection is made, on the resolved IP, so it also covers redirects and a hostname that resolves
// differently the second time.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// ErrForbiddenAddress is returned when a URL names, or resolves to, an address the server will not contact.
var ErrForbiddenAddress = errors.New("that address is not allowed: only public internet addresses can be fetched")

// Options bound a client.
type Options struct {
	// AllowPrivate is for tests that serve from a loopback address; production passes false.
	AllowPrivate bool
	// Timeout bounds a whole request, body included. Zero means no overall limit (use HeaderTimeout then).
	Timeout time.Duration
	// DialTimeout bounds connecting and the TLS handshake.
	DialTimeout time.Duration
	// HeaderTimeout bounds the wait for response headers.
	HeaderTimeout time.Duration
	// MaxRedirects is the most redirects followed.
	MaxRedirects int
}

// NewClient returns a client that refuses non-public addresses and any scheme other than http and https.
func NewClient(o Options) *http.Client {
	if o.DialTimeout == 0 {
		o.DialTimeout = 10 * time.Second
	}
	dialer := &net.Dialer{Timeout: o.DialTimeout}
	tr := &http.Transport{
		Proxy:                 nil, // never through an environment proxy: the address check must see the real destination
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   o.DialTimeout,
		ResponseHeaderTimeout: o.HeaderTimeout,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, ErrForbiddenAddress
			}
			for _, ip := range ips {
				if !o.AllowPrivate && !PublicIP(ip) {
					return nil, ErrForbiddenAddress
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
	}
	return &http.Client{
		Transport: tr,
		Timeout:   o.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > o.MaxRedirects {
				return fmt.Errorf("more than %d redirects", o.MaxRedirects)
			}
			return CheckURL(req.URL)
		},
	}
}

// CheckURL refuses a URL that is not plain http or https to a named host, or that carries credentials.
func CheckURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrForbiddenAddress
	}
	if u.User != nil || u.Hostname() == "" {
		return ErrForbiddenAddress
	}
	return nil
}

// Parse parses and checks a URL.
func Parse(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || CheckURL(u) != nil {
		return nil, ErrForbiddenAddress
	}
	return u, nil
}

// PublicIP reports whether ip is a routable public address. Loopback, private, link-local (including cloud metadata),
// unspecified, multicast and carrier-grade NAT ranges are all refused.
func PublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if cgnat := netip.MustParsePrefix("100.64.0.0/10"); cgnat.Contains(ip) {
		return false
	}
	return true
}

// Forbidden reports whether err comes from the address guard, however it was wrapped.
func Forbidden(err error) bool { return errors.Is(err, ErrForbiddenAddress) }
