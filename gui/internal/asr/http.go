package asr

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// defaultHTTPTransport serves regular HTTPS ASR requests (OpenAI and Flash)
// with HTTP/2 and persistent Keep-Alive pooling.
var defaultHTTPTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          16,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ExpectContinueTimeout: 1 * time.Second,
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
}

func httpRoundTripper() http.RoundTripper {
	if transport != defaultWSTransport {
		return transport
	}
	return defaultHTTPTransport
}

func httpClient() *http.Client {
	return &http.Client{
		Transport:     httpRoundTripper(),
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") },
	}
}

const (
	warmupCooldown = 30 * time.Second
	warmupTimeout  = 3 * time.Second
)

var warmOrigins struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func noteWarm(rawURL string) {
	origin := originOf(rawURL)
	if origin == "" {
		return
	}
	warmOrigins.mu.Lock()
	if warmOrigins.last == nil {
		warmOrigins.last = map[string]time.Time{}
	}
	warmOrigins.last[origin] = time.Now()
	warmOrigins.mu.Unlock()
}

func claimWarmup(origin string) (time.Time, bool) {
	now := time.Now()
	warmOrigins.mu.Lock()
	defer warmOrigins.mu.Unlock()
	if warmOrigins.last == nil {
		warmOrigins.last = map[string]time.Time{}
	}
	if t, ok := warmOrigins.last[origin]; ok && now.Sub(t) < warmupCooldown {
		return time.Time{}, false
	}
	warmOrigins.last[origin] = now
	return now, true
}

func releaseWarmup(origin string, stamp time.Time) {
	warmOrigins.mu.Lock()
	if warmOrigins.last != nil && warmOrigins.last[origin].Equal(stamp) {
		delete(warmOrigins.last, origin)
	}
	warmOrigins.mu.Unlock()
}

func resetWarmup() {
	warmOrigins.mu.Lock()
	warmOrigins.last = nil
	warmOrigins.mu.Unlock()
}

// Warmup pre-warms the TCP+TLS(+HTTP/2) connection for non-streaming HTTP ASR
// engines while the user is speaking, so Finish skips cold handshake latency.
// It sends an unauthenticated HEAD to the endpoint origin at most once per
// warmupCooldown per origin.
func Warmup(ctx context.Context, c Config) {
	c = Normalize(c)
	if !c.Online() || c.Streaming() || c.Validate() != nil {
		return
	}
	var target string
	switch c.Engine {
	case EngineOpenAI:
		target = openAITranscriptionURL(c.ServerURL())
	case EngineAlipay:
		target = flashEndpoint
	default:
		return
	}
	origin := originOf(target)
	if origin == "" {
		return
	}
	stamp, ok := claimWarmup(origin)
	if !ok {
		return
	}
	warmCtx, cancel := context.WithTimeout(ctx, warmupTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(warmCtx, http.MethodHead, origin+"/", nil)
	if err != nil {
		releaseWarmup(origin, stamp)
		return
	}
	resp, err := httpClient().Do(req)
	if err != nil {
		releaseWarmup(origin, stamp)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	noteWarm(origin)
}
