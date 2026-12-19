package refinement

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/vfasky/my-ai-audio/gui/internal/phonetics"
	"github.com/vfasky/my-ai-audio/gui/internal/segmentation"
	"github.com/vfasky/my-ai-audio/gui/internal/wordlists"
)

// WarmupLocal loads the local segmentation, phrase-polyphone, and public-dictionary
// indexes in the background while the user is speaking, removing cold-start latency after ASR.
func WarmupLocal(packs wordlists.Config) {
	_ = phonetics.Warmup()
	_ = segmentation.Warmup()
	if !packs.BaseDisabled || !packs.ITDisabled {
		_, _ = publicDictionary()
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

// Warmup pre-warms the TCP+TLS(+HTTP/2) connection to the remote refinement
// endpoint while the user is speaking, avoiding cold handshake latency when
// refinement runs after ASR finishes.
func Warmup(ctx context.Context, c Config) {
	if c.Mode == "off" || c.Engine != "remote" || CheckRemote(c) != nil {
		return
	}
	origin := originOf(c.Endpoint)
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
	client := &http.Client{
		Transport:     transport,
		Timeout:       warmupTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return errors.New("redirect refused") },
	}
	resp, err := client.Do(req)
	if err != nil {
		releaseWarmup(origin, stamp)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	noteWarm(origin)
}
