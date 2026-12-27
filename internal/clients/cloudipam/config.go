/*
Copyright 2026 The provider-cloudipam Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package cloudipam

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/crossplane/crossplane-runtime/v2/pkg/logging"
)

// Config is everything needed to build a Client.
type Config struct {
	URL        string
	Token      string
	CAPEM      []byte
	Insecure   bool
	Timeout    time.Duration
	MaxRetries int
	UserAgent  string
}

// Defaults of a ProviderConfig that leaves them out. Fewer retries than the
// Terraform provider: a reconcile that fails is simply retried later, and
// long waits would block a worker.
const (
	DefaultTimeout    = 30 * time.Second
	DefaultMaxRetries = 2
)

func (c Config) key() string {
	h := sha256.New()
	for _, s := range []string{c.URL, c.Token, string(c.CAPEM), strconv.FormatBool(c.Insecure), c.Timeout.String(),
		strconv.Itoa(c.MaxRetries), c.UserAgent} {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// New builds a client without contacting the server.
func New(cfg Config, log logging.Logger) (*Client, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("url must start with http:// or https:// and include a host")
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("the API token is empty")
	}
	tr, err := transport(cfg.CAPEM, cfg.Insecure)
	if err != nil {
		return nil, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if log == nil {
		log = logging.NewNopLogger()
	}
	return &Client{url: strings.TrimRight(cfg.URL, "/"), token: strings.TrimSpace(cfg.Token), userAgent: cfg.UserAgent,
		http: &http.Client{Timeout: cfg.Timeout, Transport: tr, CheckRedirect: noRedirect}, log: log,
		backoff: 500 * time.Millisecond, maxWait: 10 * time.Second, maxAttempts: 1 + max(cfg.MaxRetries, 0)}, nil
}

// noRedirect keeps the answer with the redirect: following it would send the
// token to the new address and repeat a write as a GET.
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// transport clones the default transport so every client has its own
// connection pool; a CA is added to the system roots.
func transport(caPEM []byte, insecure bool) (http.RoundTripper, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the default is an *http.Transport
	tr.MaxResponseHeaderBytes = maxHeader
	switch {
	case insecure && len(caPEM) > 0:
		return nil, errors.New("insecureSkipVerify cannot be combined with a CA certificate")
	case insecure:
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit, documented opt-in
	case len(caPEM) > 0:
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("no valid PEM certificate found in the CA Secret")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	default:
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return tr, nil
}

// MinServerVersion is the oldest cloudipam with the API this provider uses.
var MinServerVersion = [3]int{0, 1, 0}

var versionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

// ParseVersion reads the leading major.minor.patch; ok is false for anything
// else (for example "dev").
func ParseVersion(s string) (v [3]int, ok bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func older(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// CheckServer reports a wrong URL, a rejected token and a server that is too
// old. A server whose version is not a release number ("dev") is accepted.
func CheckServer(ctx context.Context, c *Client) error {
	var health struct {
		Version string `json:"version"`
	}
	if err := c.Do(ctx, http.MethodGet, "/healthz", nil, 0, &health); err != nil {
		return fmt.Errorf("cannot reach cloudipam at %s: %w", c.url, err)
	}
	if err := c.Do(ctx, http.MethodGet, "/v1/auth/me", nil, 0, nil); err != nil {
		return fmt.Errorf("cloudipam rejected the token: %w", err)
	}
	if v, ok := ParseVersion(health.Version); ok && older(v, MinServerVersion) {
		return fmt.Errorf("cloudipam %.40s is older than %d.%d.%d, the minimum this provider needs", health.Version,
			MinServerVersion[0], MinServerVersion[1], MinServerVersion[2])
	}
	return nil
}

// Cache keeps one client per configuration, so connections are reused across
// reconciles and the server is checked once (again after TTL) rather than on
// every reconcile.
type Cache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
	ttl     time.Duration
	max     int
	log     logging.Logger
	now     func() time.Time
	check   func(context.Context, *Client) error
}

type cacheEntry struct {
	c       *Client
	checked time.Time
}

// NewCache returns a cache whose clients are checked against the server again
// after ttl.
func NewCache(log logging.Logger, ttl time.Duration) *Cache {
	return &Cache{entries: map[string]cacheEntry{}, ttl: ttl, max: 256, log: log, now: time.Now, check: CheckServer}
}

// Get returns a checked client for cfg. A failed check is not cached.
func (k *Cache) Get(ctx context.Context, cfg Config) (*Client, error) {
	key := cfg.key()
	k.mu.Lock()
	e, ok := k.entries[key]
	k.mu.Unlock()
	if ok && k.now().Sub(e.checked) < k.ttl {
		return e.c, nil
	}
	c := e.c
	if c == nil {
		var err error
		if c, err = New(cfg, k.log); err != nil {
			return nil, err
		}
	}
	if err := k.check(ctx, c); err != nil {
		return nil, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.entries) >= k.max { // rotated tokens leave stale entries; start over rather than grow forever
		for _, old := range k.entries {
			old.c.http.CloseIdleConnections()
		}
		k.entries = map[string]cacheEntry{}
	}
	k.entries[key] = cacheEntry{c: c, checked: k.now()}
	return c, nil
}
