package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/uoft-tmi/ai-gateway/internal/core/detect"
	"github.com/uoft-tmi/ai-gateway/internal/core/policy"
	"github.com/uoft-tmi/ai-gateway/internal/pipeline"
	"github.com/uoft-tmi/ai-gateway/internal/ports"
)

// fakeDetector flags any text containing "secret".
type fakeDetector struct{ err error }

func (d fakeDetector) Detect(_ context.Context, text string) ([]detect.Finding, error) {
	if d.err != nil {
		return nil, d.err
	}
	if i := strings.Index(text, "secret"); i >= 0 {
		return []detect.Finding{{Category: "test", Start: i, End: i + 6}}, nil
	}
	return nil, nil
}

type fakePolicy struct {
	action policy.Action
	err    error
}

func (p fakePolicy) Decide([]detect.Finding) (policy.Action, error) { return p.action, p.err }

type spyProvider struct{ calls int }

func (s *spyProvider) Complete(context.Context, ports.Request) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"ok":true}`), nil
}

func newGateway(d ports.Detector, p policy.Policy, m ports.Provider) http.Handler {
	return New(&pipeline.Pipeline{Detector: d, Policy: p, Provider: m})
}

func chatBody(content string) string {
	return `{"model":"mock","messages":[{"role":"user","content":"` + content + `"}]}`
}

func TestChat(t *testing.T) {
	broken := errors.New("broken")
	tests := []struct {
		name      string
		detector  ports.Detector
		policy    policy.Policy
		body      string
		status    int
		forwarded int
	}{
		{"clean", fakeDetector{}, policy.Default{}, chatBody("hello"), 200, 1},
		{"email with real detector", detect.Regex{}, policy.Default{}, chatBody("my email is a@b.com"), 403, 0},
		{"flagged content", fakeDetector{}, policy.Default{}, chatBody("secret"), 403, 0},
		{"flagged earlier message", fakeDetector{}, policy.Default{},
			`{"model":"mock","messages":[{"role":"system","content":"secret"},{"role":"user","content":"hi"}]}`, 403, 0},
		{"flagged model name", fakeDetector{}, policy.Default{},
			`{"model":"secret","messages":[{"role":"user","content":"hi"}]}`, 403, 0},
		{"redact not implemented", fakeDetector{}, fakePolicy{action: policy.Redact}, chatBody("hi"), 403, 0},
		{"route local not implemented", fakeDetector{}, fakePolicy{action: policy.RouteLocal}, chatBody("hi"), 403, 0},
		{"detector error", fakeDetector{err: broken}, policy.Default{}, chatBody("hi"), 503, 0},
		{"policy error", fakeDetector{}, fakePolicy{action: policy.Allow, err: broken}, chatBody("hi"), 503, 0},
		{"unknown field", fakeDetector{}, policy.Default{},
			`{"model":"mock","messages":[{"role":"user","content":"hi"}],"user":"x"}`, 400, 0},
		{"unknown role", fakeDetector{}, policy.Default{},
			`{"model":"mock","messages":[{"role":"secret","content":"hi"}]}`, 400, 0},
		{"trailing data", fakeDetector{}, policy.Default{}, chatBody("hi") + "{}", 400, 0},
		{"no messages", fakeDetector{}, policy.Default{}, `{"model":"mock"}`, 400, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spy := &spyProvider{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(tt.body))
			newGateway(tt.detector, tt.policy, spy).ServeHTTP(rec, req)

			if rec.Code != tt.status || spy.calls != tt.forwarded {
				t.Fatalf("status %d, forwarded %d times", rec.Code, spy.calls)
			}
		})
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newGateway(fakeDetector{}, policy.Default{}, &spyProvider{}).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}
