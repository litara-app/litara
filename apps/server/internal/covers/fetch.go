package covers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/netguard"
)

const (
	maxRedirects = 3
	fetchTimeout = 10 * time.Second
)

// ErrForbiddenAddress is returned when a URL names, or resolves to, an address the server will not contact.
var ErrForbiddenAddress = netguard.ErrForbiddenAddress

// Fetcher downloads one image from a public address (see package netguard).
type Fetcher struct {
	client *http.Client
}

// NewFetcher returns a Fetcher. allowPrivate is for tests that serve from a loopback address; production passes false.
func NewFetcher(allowPrivate bool) *Fetcher {
	return &Fetcher{client: netguard.NewClient(netguard.Options{AllowPrivate: allowPrivate, Timeout: fetchTimeout,
		DialTimeout: fetchTimeout, MaxRedirects: maxRedirects})}
}

func checkScheme(u *url.URL) error { return netguard.CheckURL(u) }

func publicIP(ip netip.Addr) bool { return netguard.PublicIP(ip) }

// Get fetches rawURL and returns the normalized cover. The declared content type is ignored; the bytes decide.
func (f *Fetcher) Get(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || checkScheme(u) != nil {
		return nil, ErrForbiddenAddress
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrForbiddenAddress
	}
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp")
	req.Header.Set("User-Agent", "Litara-cover-fetch")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrForbiddenAddress) {
			return nil, ErrForbiddenAddress
		}
		return nil, fmt.Errorf("could not fetch the image: %w", errors.Unwrap(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the site answered %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxBytes {
		return nil, ErrTooLarge
	}
	return Normalize(io.LimitReader(resp.Body, MaxBytes+1))
}
