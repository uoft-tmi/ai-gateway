// Package gateway checks who is calling, then scans chat requests for sensitive
// data. It redacts or blocks what it finds, and restores redacted values in the
// reply.
package gateway

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
)

const maxRequestBytes = 1 << 20

// Gateway is the HTTP handler. Each caller is identified and rate limited. The
// request is then scanned, decided on, and forwarded only if the action is
// Allow or Redact. If any step before that fails, nothing is forwarded.
type Gateway struct {
	Keys     Keys
	Limiter  Limiter
	Detector Detector
	Policy   Policy
	Provider Provider
}

// Handler returns the gateway's HTTP routes.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/chat/completions", g.chat)
	return mux
}

// chat never logs request content, detected values or gateway keys.
func (g *Gateway) chat(w http.ResponseWriter, r *http.Request) {
	id := rand.Text()
	w.Header().Set("X-Request-ID", id)

	keyID, ok := g.Keys.identify(r)
	if !ok {
		slog.Info("caller rejected", "request_id", id)
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "invalid_key", "missing or invalid gateway key")
		return
	}
	ok, wait, err := g.Limiter.Allow(r.Context(), keyID)
	if err != nil {
		slog.Error("rate limiter failed", "request_id", id, "key_id", keyID, "error", err)
		writeError(w, http.StatusServiceUnavailable, "limiter_failed", "request was not forwarded")
		return
	}
	if !ok {
		slog.Info("rate limited", "request_id", id, "key_id", keyID)
		seconds := max(1, int(math.Ceil(wait.Seconds())))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return
	}

	req, err := decode(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid or unsupported request")
		return
	}

	inModel, inMessages, err := g.scan(r, req)
	if err != nil {
		slog.Error("detection failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "detection_failed", "request was not forwarded")
		return
	}

	findings := append(slices.Concat(inMessages...), inModel...)
	action, err := g.Policy.Decide(findings)
	if err != nil {
		slog.Error("policy failed", "request_id", id, "error", err)
		writeError(w, http.StatusServiceUnavailable, "policy_failed", "request was not forwarded")
		return
	}
	if action == Redact && len(inModel) > 0 {
		action = Block // a redacted model name would be meaningless
	}
	slog.Info("decision", "request_id", id, "key_id", keyID, "action", action, "findings", len(findings))
	w.Header().Set("X-Gateway-Action", string(action))

	var red *redaction
	switch action {
	case Allow:
	case Redact:
		req, red, err = redact(req, inMessages)
		if err != nil {
			slog.Error("redaction failed", "request_id", id, "error", err)
			writeError(w, http.StatusServiceUnavailable, "redaction_failed", "request was not forwarded")
			return
		}
	default:
		writeError(w, http.StatusForbidden, "blocked_by_policy", "request was blocked by policy")
		return
	}

	if req.Stream {
		g.stream(w, r, id, req, red)
		return
	}
	reply, err := g.Provider.Complete(r.Context(), req)
	if err == nil {
		reply, err = restoreReply(reply, red)
	}
	if err != nil {
		slog.Error("provider failed", "request_id", id, "error", err)
		writeError(w, http.StatusBadGateway, "provider_failed", "provider request failed")
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

func (g *Gateway) stream(w http.ResponseWriter, r *http.Request, id string, req Request, red *redaction) {
	body, err := g.Provider.Stream(r.Context(), req)
	if err != nil {
		slog.Error("provider failed", "request_id", id, "error", err)
		writeError(w, http.StatusBadGateway, "provider_failed", "provider request failed")
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	err = streamReply(w, body, red)
	switch {
	case err == nil:
	case r.Context().Err() != nil:
		slog.Info("client disconnected", "request_id", id)
	default:
		// The status is already sent, so report the failure in the stream.
		slog.Error("stream failed", "request_id", id, "error", err)
		_, _ = io.WriteString(w, `data: {"error":{"code":"provider_failed","message":"provider stream failed"}}`+"\n\n")
	}
}

// scan checks everything that will be sent to the provider. It returns the
// findings for the model name, and for each message.
func (g *Gateway) scan(r *http.Request, req Request) (inModel []Finding, inMessages [][]Finding, err error) {
	inModel, err = g.Detector.Detect(r.Context(), req.Model)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range req.Messages {
		found, err := g.Detector.Detect(r.Context(), m.Content)
		if err != nil {
			return nil, nil, err
		}
		inMessages = append(inMessages, found)
	}
	return inModel, inMessages, nil
}

// decode rejects unknown fields and roles, so nothing goes out unscanned.
func decode(body io.Reader) (Request, error) {
	var req Request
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
