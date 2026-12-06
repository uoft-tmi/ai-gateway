package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/uoft-tmi/ai-gateway/internal/core/detect"
	"github.com/uoft-tmi/ai-gateway/internal/core/policy"
	"github.com/uoft-tmi/ai-gateway/internal/ports"
)

type stubDetector struct {
	findings []detect.Finding
	err      error
}

func (d stubDetector) Detect(context.Context, string) ([]detect.Finding, error) {
	return d.findings, d.err
}

type spyProvider struct {
	calls int
	err   error
}

func (s *spyProvider) Complete(context.Context, ports.Request) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"ok":true}`), s.err
}

func TestHandle(t *testing.T) {
	broken := errors.New("broken")
	found := []detect.Finding{{Category: "test", Start: 0, End: 1}}
	tests := []struct {
		name      string
		detector  stubDetector
		provider  *spyProvider
		wantErr   error
		forwarded int
	}{
		{"clean", stubDetector{}, &spyProvider{}, nil, 1},
		{"findings are blocked", stubDetector{findings: found}, &spyProvider{}, ErrBlocked, 0},
		{"detector error fails closed", stubDetector{err: broken}, &spyProvider{}, ErrDetectionFailed, 0},
		{"provider error", stubDetector{}, &spyProvider{err: broken}, ErrProviderFailed, 1},
	}
	req := ports.Request{Model: "mock", Messages: []ports.Message{{Role: "user", Content: "hi"}}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &Pipeline{Detector: tt.detector, Policy: policy.Default{}, Provider: tt.provider}
			_, err := p.Handle(context.Background(), req)
			if !errors.Is(err, tt.wantErr) || tt.provider.calls != tt.forwarded {
				t.Fatalf("err %v, forwarded %d times", err, tt.provider.calls)
			}
		})
	}
}
