// Package provider sends chat requests to a model.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Message is one chat message. Only plain text content is supported.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is the supported subset of an OpenAI chat completion request. Every
// field here is sent to the model, so any new text field must also be scanned.
type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

// Provider returns a model's reply as OpenAI chat completion JSON.
type Provider interface {
	Complete(ctx context.Context, req Request) (json.RawMessage, error)
}

const maxReplyBytes = 10 << 20

// OpenAICompatible calls an OpenAI-style /v1/chat/completions endpoint without
// authentication, which is enough for the mock provider.
type OpenAICompatible struct {
	url    string
	client *http.Client
}

// NewOpenAICompatible returns a Provider for the server at baseURL.
func NewOpenAICompatible(baseURL string, client *http.Client) *OpenAICompatible {
	return &OpenAICompatible{
		url:    strings.TrimRight(baseURL, "/") + "/v1/chat/completions",
		client: client,
	}
}

// Complete implements Provider.
func (p *OpenAICompatible) Complete(ctx context.Context, r Request) (json.RawMessage, error) {
	body, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("encode provider request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build provider request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call provider: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider returned status %d", resp.StatusCode)
	}
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes))
	if err != nil {
		return nil, fmt.Errorf("read provider reply: %w", err)
	}
	if !json.Valid(reply) {
		return nil, errors.New("provider returned invalid JSON")
	}
	return reply, nil
}
