// Command gateway starts the HTTP server.
//
// "gateway newkey ID" creates a gateway key for a caller instead.
package main

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

const (
	defaultPerMinute = 60
	maxPerMinute     = 1_000_000
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "newkey" {
			return errors.New("usage: gateway [newkey ID]")
		}
		return newKey(args[1])
	}

	entries := os.Getenv("GATEWAY_KEYS")
	if entries == "" {
		return errors.New(`GATEWAY_KEYS is not set; create a key with "gateway newkey ID"`)
	}
	keys, err := gateway.ParseKeys(entries)
	if err != nil {
		return fmt.Errorf("GATEWAY_KEYS: %w", err)
	}
	perMinute := defaultPerMinute
	if s := os.Getenv("RATE_LIMIT_PER_MINUTE"); s != "" {
		if perMinute, err = strconv.Atoi(s); err != nil || perMinute < 1 || perMinute > maxPerMinute {
			return errors.New("RATE_LIMIT_PER_MINUTE must be a whole number from 1 to 1000000")
		}
	}

	gw := &gateway.Gateway{
		Keys:     keys,
		Limiter:  gateway.NewMemoryLimiter(perMinute),
		Detector: gateway.Regex{},
		Policy:   gateway.RedactEmails{},
		Provider: gateway.NewHTTPProvider(cmp.Or(os.Getenv("PROVIDER_URL"), "http://localhost:9000"), client()),
	}

	srv := &http.Server{
		Addr:              cmp.Or(os.Getenv("LISTEN_ADDR"), "127.0.0.1:8080"),
		Handler:           gw.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
	}
	slog.Info("gateway listening", "addr", srv.Addr, "keys", len(keys), "per_minute", perMinute)
	return srv.ListenAndServe()
}

// newKey prints a new key. The key itself is shown only this once.
func newKey(id string) error {
	key, entry, err := gateway.NewKey(id)
	if err != nil {
		return err
	}
	fmt.Printf("Give this key to the caller. It can't be shown again:\n  %s\n\n", key)
	fmt.Printf("Add this to the gateway's settings:\n  GATEWAY_KEYS=%s\n", entry)
	return nil
}

// client does not follow redirects, which could resend a prompt elsewhere. It
// limits the wait for a reply to start, but not how long a stream can run.
func client() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 60 * time.Second
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
