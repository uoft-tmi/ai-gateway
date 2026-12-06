// Package pipeline scans a chat request, decides what to do, and forwards it if allowed.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/uoft-tmi/ai-gateway/internal/core/detect"
	"github.com/uoft-tmi/ai-gateway/internal/core/policy"
	"github.com/uoft-tmi/ai-gateway/internal/ports"
)

// Errors returned by Handle.
var (
	ErrDetectionFailed = errors.New("detection failed")
	ErrPolicyFailed    = errors.New("policy evaluation failed")
	ErrBlocked         = errors.New("blocked by policy")
	ErrProviderFailed  = errors.New("provider failed")
)

// Pipeline runs requests through detection, policy and the provider.
type Pipeline struct {
	Detector ports.Detector
	Policy   policy.Policy
	Provider ports.Provider
}

// Outcome is what happened to a request.
type Outcome struct {
	Action policy.Action
	Reply  json.RawMessage
}

// Handle forwards the request only if the policy allows it.
func (p *Pipeline) Handle(ctx context.Context, req ports.Request) (Outcome, error) {
	findings, err := p.scan(ctx, req)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrDetectionFailed, err)
	}

	action, err := p.Policy.Decide(findings)
	if err != nil {
		return Outcome{}, fmt.Errorf("%w: %w", ErrPolicyFailed, err)
	}

	// Redact and RouteLocal are not implemented, so only Allow forwards.
	if action != policy.Allow {
		return Outcome{Action: action}, ErrBlocked
	}

	reply, err := p.Provider.Complete(ctx, req)
	if err != nil {
		return Outcome{Action: action}, fmt.Errorf("%w: %w", ErrProviderFailed, err)
	}
	return Outcome{Action: action, Reply: reply}, nil
}

func (p *Pipeline) scan(ctx context.Context, req ports.Request) ([]detect.Finding, error) {
	texts := []string{req.Model}
	for _, m := range req.Messages {
		texts = append(texts, m.Content)
	}
	var findings []detect.Finding
	for _, text := range texts {
		found, err := p.Detector.Detect(ctx, text)
		if err != nil {
			return nil, err
		}
		findings = append(findings, found...)
	}
	return findings, nil
}
