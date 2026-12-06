// Command gateway starts the HTTP server.
package main

import (
	"cmp"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/adapters/provider"
	"github.com/uoft-tmi/ai-gateway/internal/core/detect"
	"github.com/uoft-tmi/ai-gateway/internal/core/policy"
	"github.com/uoft-tmi/ai-gateway/internal/pipeline"
	"github.com/uoft-tmi/ai-gateway/internal/server"
)

func main() {
	if name := cmp.Or(os.Getenv("PROVIDER"), "mock"); name != "mock" {
		slog.Error("only PROVIDER=mock is implemented", "provider", name)
		os.Exit(1)
	}

	model := provider.NewOpenAICompatible(
		cmp.Or(os.Getenv("MOCK_PROVIDER_URL"), "http://localhost:9000"),
		client(60*time.Second),
	)

	gw := &pipeline.Pipeline{Detector: detect.Regex{}, Policy: policy.Default{}, Provider: model}

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("LISTEN_ADDR"), "127.0.0.1:8080"),
		Handler:           server.New(gw),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	slog.Info("gateway listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// client does not follow redirects, which could resend a prompt elsewhere.
func client(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
