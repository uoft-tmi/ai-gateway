// Package server is the gateway's HTTP API.
package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/uoft-tmi/ai-gateway/internal/pipeline"
	"github.com/uoft-tmi/ai-gateway/internal/ports"
)

const maxRequestBytes = 1 << 20

type gateway struct {
	pipeline *pipeline.Pipeline
}

// New returns the gateway's HTTP handler.
func New(p *pipeline.Pipeline) http.Handler {
	g := &gateway{pipeline: p}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/chat/completions", g.chat)
	return mux
}

// chat never logs request content or detected values.
func (g *gateway) chat(w http.ResponseWriter, r *http.Request) {
	id := rand.Text()
	w.Header().Set("X-Request-ID", id)

	req, err := decode(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid or unsupported request")
		return
	}

	out, err := g.pipeline.Handle(r.Context(), req)
	if out.Action != "" {
		slog.Info("decision", "request_id", id, "action", out.Action)
		w.Header().Set("X-Gateway-Action", string(out.Action))
	}
	switch {
	case errors.Is(err, pipeline.ErrDetectionFailed):
		slog.Error("detection failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "detection_failed", "request was not forwarded")
	case errors.Is(err, pipeline.ErrPolicyFailed):
		slog.Error("policy failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "policy_failed", "request was not forwarded")
	case errors.Is(err, pipeline.ErrBlocked):
		writeError(w, http.StatusForbidden, "blocked_by_policy", "request was blocked by policy")
	case errors.Is(err, pipeline.ErrProviderFailed):
		slog.Error("provider failed", "request_id", id, "error", err)
		writeError(w, http.StatusBadGateway, "provider_failed", "provider request failed")
	case err != nil:
		slog.Error("request failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "internal_error", "request was not forwarded")
	default:
		writeJSON(w, http.StatusOK, out.Reply)
	}
}

// decode rejects unknown fields and roles, so nothing goes out unscanned.
func decode(body io.Reader) (ports.Request, error) {
	var req ports.Request
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return req, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return req, errors.New("data after request body")
	}
	if req.Model == "" || len(req.Messages) == 0 {
		return req, errors.New("model and messages are required")
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "system", "developer", "user", "assistant":
		default:
			return req, errors.New("unsupported role")
		}
	}
	return req, nil
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
