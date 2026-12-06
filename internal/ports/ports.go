// Package ports defines the interfaces the pipeline depends on.
package ports

import (
	"context"
	"encoding/json"

	"github.com/uoft-tmi/ai-gateway/internal/core/detect"
)

// Detector finds sensitive information in text.
type Detector interface {
	Detect(ctx context.Context, text string) ([]detect.Finding, error)
}

// Message is one chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request is the supported subset of an OpenAI chat completion request.
type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

// Provider returns a model's reply as OpenAI chat completion JSON.
type Provider interface {
	Complete(ctx context.Context, req Request) (json.RawMessage, error)
}
