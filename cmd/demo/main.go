// Command demo shows what the gateway does to a prompt. It runs the gateway
// and a mock provider in one process, so it needs no setup or API key.
//
// It prints prompts to the terminal, so use made-up data.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
	"github.com/uoft-tmi/ai-gateway/internal/mockllm"
)

func main() {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	steps := []step{
		{"unknown app", false, "Hello, let me in"},
		{"known app", true, "Write a reply to jane@example.com"},
		{"known app", true, "Why does my key sk-" + strings.Repeat("x", 24) + " not work?"},
	}
	if len(os.Args) > 1 {
		steps = []step{{"known app", true, strings.Join(os.Args[1:], " ")}}
	}
	for _, s := range steps {
		if err := run(os.Stdout, s, 30*time.Millisecond); err != nil {
			fmt.Fprintln(os.Stderr, "demo failed:", err)
			os.Exit(1)
		}
	}
}

type step struct {
	caller string
	hasKey bool
	prompt string
}

// run sends one prompt through the gateway and prints what happens to it.
func run(out io.Writer, s step, delay time.Duration) error {
	key, entry, err := gateway.NewKey("demo")
	if err != nil {
		return err
	}
	keys, err := gateway.ParseKeys(entry)
	if err != nil {
		return err
	}
	received := make(chan string, 1)
	provider := httptest.NewServer(&mockllm.Server{
		Delay:     delay,
		OnRequest: func(r gateway.Request) { received <- r.Messages[0].Content },
	})
	defer provider.Close()
	gw := httptest.NewServer((&gateway.Gateway{
		Keys:     keys,
		Limiter:  gateway.NewMemoryLimiter(60),
		Detector: gateway.Regex{},
		Policy:   gateway.RedactEmails{},
		Provider: gateway.NewHTTPProvider(provider.URL, provider.Client()),
	}).Handler())
	defer gw.Close()

	body, err := json.Marshal(gateway.Request{
		Model: "mock", Stream: true,
		Messages: []gateway.Message{{Role: "user", Content: s.prompt}},
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\nYOU SENT (%s)\n  %s\n", s.caller, s.prompt)
	req, err := http.NewRequest(http.MethodPost, gw.URL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	if s.hasKey {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	fmt.Fprint(out, "\nAI PROVIDER RECEIVED\n")
	select {
	case text := <-received:
		fmt.Fprintf(out, "  %s\n", text)
	default:
		fmt.Fprintln(out, "  (nothing)")
	}

	fmt.Fprint(out, "\nYOU GOT BACK\n  ")
	defer fmt.Fprint(out, "\n\n"+strings.Repeat("-", 60)+"\n")
	if resp.StatusCode != http.StatusOK {
		var reply struct {
			Error struct{ Message string }
		}
		if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
			return err
		}
		fmt.Fprintf(out, "%d %s: %s", resp.StatusCode, http.StatusText(resp.StatusCode), reply.Error.Message)
		return nil
	}
	return printReply(out, resp.Body)
}

func printReply(out io.Writer, body io.Reader) error {
	lines := bufio.NewScanner(body)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			return nil
		}
		var event struct {
			Choices []struct {
				Delta gateway.Message `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return err
		}
		for _, c := range event.Choices {
			fmt.Fprint(out, strings.ReplaceAll(c.Delta.Content, "\n", "\n  "))
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
