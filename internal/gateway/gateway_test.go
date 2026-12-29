package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeDetector flags any text containing "secret".
type fakeDetector struct{ err error }

func (d fakeDetector) Detect(_ context.Context, text string) ([]Finding, error) {
	if d.err != nil {
		return nil, d.err
	}
	if i := strings.Index(text, "secret"); i >= 0 {
		return []Finding{{Category: "test", Start: i, End: i + 6}}, nil
	}
	return nil, nil
}

// badPosition reports a finding outside the text of any message.
type badPosition struct{}

func (badPosition) Detect(_ context.Context, text string) ([]Finding, error) {
	if text == "mock" {
		return nil, nil
	}
	return []Finding{{Category: "email", Start: 0, End: len(text) + 1}}, nil
}

type fakePolicy struct {
	action Action
	err    error
}

func (p fakePolicy) Decide([]Finding) (Action, error) { return p.action, p.err }

type spyProvider struct {
	calls int
	err   error
}

func (s *spyProvider) Complete(context.Context, Request) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"ok":true}`), s.err
}

func (s *spyProvider) Stream(context.Context, Request) (io.ReadCloser, error) {
	s.calls++
	return io.NopCloser(strings.NewReader("data: [DONE]\n\n")), s.err
}

func chatBody(content string) string {
	return `{"model":"mock","messages":[{"role":"user","content":"` + content + `"}]}`
}

func TestChat(t *testing.T) {
	broken := errors.New("broken")
	allow := RedactEmails{}
	tests := []struct {
		name      string
		detector  Detector
		policy    Policy
		provider  *spyProvider
		body      string
		status    int
		forwarded int
	}{
		{"clean", fakeDetector{}, allow, &spyProvider{}, chatBody("hello"), 200, 1},
		{"email with real detector", Regex{}, allow, &spyProvider{}, chatBody("my email is a@b.com"), 200, 1},
		{"email and credential", Regex{}, allow, &spyProvider{}, chatBody("a@b.com AKIA" + strings.Repeat("X", 16)), 403, 0},
		{"email in model name", Regex{}, allow, &spyProvider{},
			`{"model":"a@b.com","messages":[{"role":"user","content":"hi"}]}`, 403, 0},
		{"faulty detector position", badPosition{}, fakePolicy{action: Redact}, &spyProvider{}, chatBody("hi"), 503, 0},
		{"unknown action", fakeDetector{}, fakePolicy{action: "other"}, &spyProvider{}, chatBody("hi"), 403, 0},
		{"stream provider error", fakeDetector{}, allow, &spyProvider{err: broken},
			`{"model":"mock","stream":true,"messages":[{"role":"user","content":"hi"}]}`, 502, 1},
		{"flagged content", fakeDetector{}, allow, &spyProvider{}, chatBody("secret"), 403, 0},
		{"flagged earlier message", fakeDetector{}, allow, &spyProvider{},
			`{"model":"mock","messages":[{"role":"system","content":"secret"},{"role":"user","content":"hi"}]}`, 403, 0},
		{"flagged model name", fakeDetector{}, allow, &spyProvider{},
			`{"model":"secret","messages":[{"role":"user","content":"hi"}]}`, 403, 0},
		{"policy blocks", fakeDetector{}, fakePolicy{action: Block}, &spyProvider{}, chatBody("hi"), 403, 0},
		{"detector error", fakeDetector{err: broken}, allow, &spyProvider{}, chatBody("hi"), 503, 0},
		{"policy error", fakeDetector{}, fakePolicy{action: Allow, err: broken}, &spyProvider{}, chatBody("hi"), 503, 0},
		{"provider error", fakeDetector{}, allow, &spyProvider{err: broken}, chatBody("hi"), 502, 1},
		{"unknown field", fakeDetector{}, allow, &spyProvider{},
			`{"model":"mock","messages":[{"role":"user","content":"hi"}],"user":"x"}`, 400, 0},
		{"unknown role", fakeDetector{}, allow, &spyProvider{},
			`{"model":"mock","messages":[{"role":"secret","content":"hi"}]}`, 400, 0},
		{"trailing data", fakeDetector{}, allow, &spyProvider{}, chatBody("hi") + "{}", 400, 0},
		{"no messages", fakeDetector{}, allow, &spyProvider{}, `{"model":"mock"}`, 400, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keys, auth := testKey(t, "app")
			gw := &Gateway{Keys: keys, Limiter: NewMemoryLimiter(60), Detector: tt.detector, Policy: tt.policy, Provider: tt.provider}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			req.Header.Set("Authorization", auth)
			gw.Handler().ServeHTTP(rec, req)

			if rec.Code != tt.status || tt.provider.calls != tt.forwarded {
				t.Fatalf("status %d, forwarded %d times", rec.Code, tt.provider.calls)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	gw := &Gateway{Detector: fakeDetector{}, Policy: RedactEmails{}, Provider: &spyProvider{}}
	rec := httptest.NewRecorder()
	gw.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}
