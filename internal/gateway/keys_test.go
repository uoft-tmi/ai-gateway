package gateway

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// testKey returns a new key's settings and its Authorization header.
func testKey(t *testing.T, id string) (Keys, string) {
	t.Helper()
	key, entry, err := NewKey(id)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := ParseKeys(entry)
	if err != nil {
		t.Fatal(err)
	}
	return keys, "Bearer " + key
}

func TestNewKeyStoresOnlyAHash(t *testing.T) {
	key, entry, err := NewKey("app")
	if err != nil || strings.Contains(entry, key) {
		t.Fatalf("entry %q contains the key, or err %v", entry, err)
	}
	if other, _, _ := NewKey("app"); other == key {
		t.Fatal("two new keys are the same")
	}
	for _, id := range []string{"", "a b", "a:b", "a,b", strings.Repeat("a", 65)} {
		if _, _, err := NewKey(id); err == nil {
			t.Errorf("ID %q: want an error", id)
		}
	}
}

func TestParseKeys(t *testing.T) {
	_, a, _ := NewKey("a")
	_, a2, _ := NewKey("a")
	_, b, _ := NewKey("b")
	if keys, err := ParseKeys(a + ", " + a2 + "," + b); err != nil || len(keys) != 3 {
		t.Fatalf("got %d keys, err %v", len(keys), err)
	}
	const secret = "gw_SYNTHETIC"
	for _, s := range []string{"", secret, "a:", "a:" + secret, "a:abcd", a + ",", a + "," + a, ":" + strings.Repeat("0", 64)} {
		_, err := ParseKeys(s)
		if err == nil {
			t.Errorf("%q: want an error", s)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("error shows the entry: %v", err)
		}
	}
}

// spyDetector counts scans.
type spyDetector struct{ calls int }

func (d *spyDetector) Detect(context.Context, string) ([]Finding, error) {
	d.calls++
	return nil, nil
}

type fakeLimiter struct {
	ok   bool
	wait time.Duration
	err  error
	ids  []string
}

func (l *fakeLimiter) Allow(_ context.Context, id string) (bool, time.Duration, error) {
	l.ids = append(l.ids, id)
	return l.ok, l.wait, l.err
}

func TestCallerChecks(t *testing.T) {
	keys, auth := testKey(t, "app")
	key := strings.TrimPrefix(auth, "Bearer ")
	open := fakeLimiter{ok: true}
	tests := []struct {
		name, auth string
		keys       Keys
		limiter    fakeLimiter
		status     int
		retryAfter string
	}{
		{"valid key", auth, keys, open, 200, ""},
		{"lowercase scheme", "bearer " + key, keys, open, 200, ""},
		{"no key", "", keys, open, 401, ""},
		{"empty key", "Bearer ", keys, open, 401, ""},
		{"wrong key", auth + "x", keys, open, 401, ""},
		{"wrong scheme", "Basic " + key, keys, open, 401, ""},
		{"no keys configured", auth, nil, open, 401, ""},
		{"over the limit", auth, keys, fakeLimiter{wait: 1500 * time.Millisecond}, 429, "2"},
		{"over the limit, short wait", auth, keys, fakeLimiter{wait: time.Millisecond}, 429, "1"},
		{"limiter error", auth, keys, fakeLimiter{ok: true, err: errors.New("broken")}, 503, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			old := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			defer slog.SetDefault(old)

			detector, provider := &spyDetector{}, &spyProvider{}
			gw := &Gateway{Keys: tt.keys, Limiter: &tt.limiter, Detector: detector, Policy: RedactEmails{}, Provider: provider}
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(chatBody("hi")))
			req.Header.Set("Authorization", tt.auth)
			rec := httptest.NewRecorder()
			gw.Handler().ServeHTTP(rec, req)

			if rec.Code != tt.status || rec.Header().Get("Retry-After") != tt.retryAfter {
				t.Errorf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
			}
			if tt.status != 200 && (detector.calls > 0 || provider.calls > 0) {
				t.Error("a rejected request was scanned or forwarded")
			}
			if tt.status == 401 && len(tt.limiter.ids) > 0 {
				t.Error("an unknown caller used up a limit")
			}
			if tt.status != 401 && !slices.Equal(tt.limiter.ids, []string{"app"}) {
				t.Errorf("limited %q, want one request for the caller's own ID", tt.limiter.ids)
			}
			if strings.Contains(logs.String()+rec.Body.String(), key) {
				t.Error("the key was logged or returned")
			}
			if tt.status != 401 && !strings.Contains(logs.String(), "key_id=app") {
				t.Errorf("the key ID is missing from the logs: %s", logs.String())
			}
		})
	}
}

func TestGatewayKeyIsNotForwarded(t *testing.T) {
	gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the gateway key reached the provider")
		}
		_, _ = w.Write([]byte(`{}`))
	})
	resp, err := post(testContext(t), gw, "hi", false)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
