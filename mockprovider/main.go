// Command mockprovider is a fake LLM API that returns a canned reply, so
// development costs nothing.
package main

import (
	"cmp"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"
)

const reply = `{"id":"mock","object":"chat.completion","model":"mock","choices":[{"index":0,` +
	`"message":{"role":"assistant","content":"This is a canned reply."},"finish_reason":"stop"}]}`

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, _ *http.Request) {
		slog.Info("request received")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	})

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("LISTEN_ADDR"), "127.0.0.1:9000"),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	slog.Info("mock provider listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
