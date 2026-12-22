package oci

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const hub = "registry-1.docker.io"

type credential struct {
	token string
	until time.Time
}
type transport struct {
	observe func(bool)
	base    http.RoundTripper
	mu      sync.Mutex
	tokens  map[string]credential
}

func (t *transport) CloseIdleConnections() {
	if c, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// Client retains the configured dial and proxy policy for all destinations.
func Client(base *http.Client) *http.Client {
	return ClientWithObserver(base, nil)
}
func ClientWithObserver(base *http.Client, observe func(bool)) *http.Client {
	c := *base
	c.Transport = &transport{observe: observe, base: base.Transport, tokens: make(map[string]credential)}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Referer")
		first := via[0].URL
		parts := route.FindStringSubmatch(strings.TrimPrefix(first.Path, "/"))
		if first.Host == hub && first.Scheme == "https" && parts != nil && parts[2] == "blobs" && len(via) < 5 && req.URL.Scheme == "https" && req.URL.User == nil {
			switch req.URL.Host {
			case "production.cloudflare.docker.com", "production.cloudfront.docker.com", "docker-images-prod.6aa30f8b08e16409b46e0173d6de2f56.r2.cloudflarestorage.com":
				req.Header.Del("Authorization")
				return nil
			}
		}
		return base.CheckRedirect(req, via)
	}
	return &c
}

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	m := route.FindStringSubmatch(strings.TrimPrefix(req.URL.Path, "/"))
	if m != nil && m[2] == "manifests" {
		req.Header.Set("Accept", accept)
	}
	res, err := t.fetch(req, m)
	if err == nil && m != nil && m[2] == "manifests" {
		// Accept is constant for this cache namespace. Preserve all other variance.
		vary := res.Header.Values("Vary")
		res.Header.Del("Vary")
		for _, line := range vary {
			for field := range strings.SplitSeq(line, ",") {
				if !strings.EqualFold(strings.TrimSpace(field), "Accept") {
					res.Header.Add("Vary", field)
				}
			}
		}
	}
	return res, err
}

// Accept quoted registry challenge parameters. The registry never controls
// the requested privileges or an arbitrary remote token issuer.
var parameter = regexp.MustCompile(`^([a-zA-Z_]+)\s*=\s*"([^"\\]*)"\s*(,|$)`)

func issuer(origin *url.URL, challenge string) (*url.URL, string, error) {
	bad := errors.New("unsupported registry challenge")
	scheme, rest, ok := strings.Cut(challenge, " ")
	if !ok || !strings.EqualFold(scheme, "bearer") {
		return nil, "", bad
	}
	params := map[string]string{}
	for rest != "" {
		m := parameter.FindStringSubmatch(strings.TrimSpace(rest))
		if m == nil {
			return nil, "", bad
		}
		key := strings.ToLower(m[1])
		if _, exists := params[key]; exists {
			return nil, "", bad
		}
		params[key] = m[2]
		rest = strings.TrimSpace(rest)[len(m[0]):]
	}
	u, err := url.Parse(params["realm"])
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Host == "" {
		return nil, "", bad
	}
	if origin.Host == hub {
		if u.String() != "https://auth.docker.io/token" || params["service"] != "registry.docker.io" {
			return nil, "", bad
		}
	} else if u.Host != origin.Host {
		return nil, "", bad
	}
	return u, params["service"], nil
}

func (t *transport) fetch(req *http.Request, m []string) (*http.Response, error) {
	if m == nil || req.URL.Scheme != "https" || req.Response != nil {
		return t.base.RoundTrip(req)
	}
	key := req.URL.Host + "/" + m[1]
	t.mu.Lock()
	cached := t.tokens[key]
	t.mu.Unlock()
	hit := time.Now().Before(cached.until)
	if t.observe != nil {
		t.observe(hit)
	}
	if hit {
		req.Header.Set("Authorization", "Bearer "+cached.token)
	}
	res, err := t.base.RoundTrip(req)
	if err != nil || res.StatusCode != 401 {
		return res, err
	}
	res.Body.Close()
	t.mu.Lock()
	if t.tokens[key] == cached {
		delete(t.tokens, key)
	}
	t.mu.Unlock()
	u, service, err := issuer(req.URL, res.Header.Get("WWW-Authenticate"))
	if err != nil {
		return nil, err
	}
	q := url.Values{"scope": {"repository:" + m[1] + ":pull"}}
	if service != "" {
		q.Set("service", service)
	}
	u.RawQuery = q.Encode()
	auth, err := http.NewRequestWithContext(req.Context(), "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	token, err := t.base.RoundTrip(auth)
	if err != nil {
		return nil, err
	}
	if token.StatusCode == 429 {
		return token, nil
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(token.Body, limit+1))
	token.Body.Close()
	var body struct {
		Token       string
		AccessToken string    `json:"access_token"`
		Expires     *int      `json:"expires_in"`
		Issued      time.Time `json:"issued_at"`
	}
	if err != nil || token.StatusCode != 200 || len(data) > limit || json.Unmarshal(data, &body) != nil {
		return nil, errors.New("registry token unavailable")
	}
	if body.Token == "" {
		body.Token = body.AccessToken
	}
	if body.Token == "" || strings.ContainsAny(body.Token, "\r\n") {
		return nil, errors.New("invalid registry token")
	}
	seconds := 60
	if body.Expires != nil {
		seconds = min(*body.Expires, 3600)
	}
	if !body.Issued.IsZero() && body.Issued.Before(start) {
		start = body.Issued
	}
	retry := req.Clone(req.Context())
	retry.Header.Set("Authorization", "Bearer "+body.Token)
	res, err = t.base.RoundTrip(retry)
	if err == nil && res.StatusCode >= 200 && res.StatusCode < 400 && seconds > 10 {
		t.mu.Lock()
		if len(t.tokens) >= 64 {
			for k := range t.tokens {
				delete(t.tokens, k)
				break
			}
		}
		t.tokens[key] = credential{body.Token, start.Add(time.Duration(seconds-10) * time.Second)}
		t.mu.Unlock()
	}
	return res, err
}
