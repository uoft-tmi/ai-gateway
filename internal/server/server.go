// Package server is the gateway's HTTP API: detect, decide, then forward.
package server

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/uoft-tmi/ai-gateway/internal/detect"
	"github.com/uoft-tmi/ai-gateway/internal/policy"
	"github.com/uoft-tmi/ai-gateway/internal/provider"
)

const maxRequestBytes = 1 << 20

type gateway struct {
	detector detect.Detector
	policy   policy.Policy
	provider provider.Provider
}

// New returns the gateway's HTTP handler.
func New(d detect.Detector, p policy.Policy, m provider.Provider) http.Handler {
	g := &gateway{detector: d, policy: p, provider: m}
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

	// Scan every string that would be sent to the provider.
	texts := []string{req.Model}
	for _, m := range req.Messages {
		texts = append(texts, m.Content)
	}
	var findings []detect.Finding
	for _, text := range texts {
		found, err := g.detector.Detect(r.Context(), text)
		if err != nil {
			slog.Error("detection failed", "request_id", id, "error", err)
			writeError(w, http.StatusServiceUnavailable, "detection_failed", "request was not forwarded")
			return
		}
		findings = append(findings, found...)
	}

	action, err := g.policy.Decide(findings)
	if err != nil {
		slog.Error("policy failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "policy_failed", "request was not forwarded")
		return
	}
	slog.Info("decision", "request_id", id, "action", action)
	w.Header().Set("X-Gateway-Action", string(action))

	// Only Allow forwards. Until Redact and RouteLocal are implemented, they
	// send nothing, the same as Block.
	if action != policy.Allow {
		writeError(w, http.StatusForbidden, "blocked_by_policy", "request was blocked by policy")
		return
	}

	reply, err := g.provider.Complete(r.Context(), req)
	if err != nil {
		slog.Error("provider failed", "request_id", id, "error", err)
		writeError(w, http.StatusBadGateway, "provider_failed", "provider request failed")
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

// decode rejects unknown fields and roles, so nothing goes out unscanned.
func decode(body io.Reader) (provider.Request, error) {
	var req provider.Request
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
