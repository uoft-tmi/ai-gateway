package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const testTimeout = 5 * time.Second

// testServer is a running gateway and the Authorization header it accepts.
type testServer struct {
	URL, auth string
}

// startGateway runs a real gateway in front of a fake provider.
func startGateway(t *testing.T, provider http.HandlerFunc) testServer {
	t.Helper()
	keys, auth := testKey(t, "app")
	p := httptest.NewServer(provider)
	t.Cleanup(p.Close)
	gw := httptest.NewUnstartedServer((&Gateway{
		Keys: keys, Limiter: NewMemoryLimiter(60),
		Detector: Regex{}, Policy: RedactEmails{}, Provider: NewHTTPProvider(p.URL, p.Client()),
	}).Handler())
	gw.Config.ReadTimeout = 200 * time.Millisecond
	gw.Start()
	t.Cleanup(gw.Close)
	return testServer{URL: gw.URL, auth: auth}
}

func post(ctx context.Context, gw testServer, content string, stream bool) (*http.Response, error) {
	body, err := json.Marshal(Request{
		Model: "mock", Stream: stream, Messages: []Message{{Role: "user", Content: content}},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gw.URL+"/v1/chat/completions", strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", gw.auth)
	return http.DefaultClient.Do(req)
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	return ctx
}

func sendEvent(w http.ResponseWriter, content, finish string) {
	_, _ = fmt.Fprintf(w, `data: {"id":"x","choices":[{"index":0,"delta":{"content":%q},"finish_reason":%s}]}`+"\n\n", content, finish)
	w.(http.Flusher).Flush()
}

func startEvents(w http.ResponseWriter, r *http.Request) string {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	return string(body)
}

// readStream joins the text of a stream and reports how it ended.
func readStream(body io.Reader) (text string, done, failed bool) {
	lines := bufio.NewScanner(body)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			done = true
			continue
		}
		var event struct {
			Error   any
			Choices []struct{ Delta Message }
		}
		if json.Unmarshal([]byte(data), &event) != nil || event.Error != nil {
			failed = true
		}
		for _, c := range event.Choices {
			text += c.Delta.Content
		}
	}
	return text, done, failed
}

func TestRedactsAndRestores(t *testing.T) {
	const reply = "To [EMAIL_1] <b> & [EMAIL_1]"
	for _, stream := range []bool{false, true} {
		t.Run(fmt.Sprintf("stream=%v", stream), func(t *testing.T) {
			received := make(chan string, 1)
			gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if !stream {
					body, _ := io.ReadAll(r.Body)
					received <- string(body)
					_, _ = fmt.Fprintf(w, `{"id":"x","created":1234567890123456789,"choices":[{"message":{"content":%q}}]}`, reply)
					return
				}
				received <- startEvents(w, r)
				_, _ = io.WriteString(w, ": comment\n\n")
				for _, c := range reply {
					sendEvent(w, string(c), "null")
				}
				sendEvent(w, "", `"stop"`)
				_, _ = io.WriteString(w, "data: [DONE]\n\n")
			})
			resp, err := post(testContext(t), gw, "Reply to jane@example.com", stream)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			sent := <-received
			if strings.Contains(sent, "jane") || !strings.Contains(sent, "[EMAIL_1]") {
				t.Errorf("provider received %s", sent)
			}
			if got := resp.Header.Get("X-Gateway-Action"); got != "redact" {
				t.Errorf("action %q", got)
			}
			const want = "To jane@example.com <b> & jane@example.com"
			if stream {
				if text, done, failed := readStream(resp.Body); text != want || !done || failed {
					t.Errorf("text %q, done %v, failed %v", text, done, failed)
				}
				return
			}
			body, _ := io.ReadAll(resp.Body)
			if !strings.Contains(string(body), "jane@example.com") || strings.Contains(string(body), "EMAIL_1") ||
				!strings.Contains(string(body), "1234567890123456789") {
				t.Errorf("reply %s", body)
			}
		})
	}
}

// Text that only looks like the start of a placeholder must still arrive.
func TestStreamFlushesHeldText(t *testing.T) {
	for _, finish := range []string{"null", `"stop"`} {
		gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
			startEvents(w, r)
			sendEvent(w, "ends with [EMA", finish)
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
		})
		resp, err := post(testContext(t), gw, "a@b.com", true)
		if err != nil {
			t.Fatal(err)
		}
		if text, done, _ := readStream(resp.Body); text != "ends with [EMA" || !done {
			t.Errorf("finish %s: text %q, done %v", finish, text, done)
		}
		resp.Body.Close()
	}
}

// The provider waits for the client to read the first piece, so a gateway that
// buffers can't pass. The wait is longer than the server's ReadTimeout, which
// must not cut off a slow reply.
func TestStreamIsImmediateAndOutlivesReadTimeout(t *testing.T) {
	gotFirst := make(chan struct{})
	gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
		startEvents(w, r)
		sendEvent(w, "one", "null")
		select {
		case <-gotFirst:
		case <-r.Context().Done():
			return
		}
		time.Sleep(400 * time.Millisecond)
		sendEvent(w, "two", `"stop"`)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})
	resp, err := post(testContext(t), gw, "hi", true)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := bufio.NewReader(resp.Body)
	if line, err := body.ReadString('\n'); err != nil || !strings.Contains(line, "one") {
		t.Fatalf("first line %q, err %v", line, err)
	}
	close(gotFirst)
	if text, done, failed := readStream(body); text != "two" || !done || failed {
		t.Fatalf("text %q, done %v, failed %v", text, done, failed)
	}
}

func TestDisconnectCancelsProvider(t *testing.T) {
	cancelled := make(chan struct{})
	gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
		startEvents(w, r)
		sendEvent(w, "one", "null")
		select {
		case <-r.Context().Done():
			close(cancelled)
		case <-time.After(testTimeout):
		}
	})
	ctx, cancel := context.WithCancel(testContext(t))
	resp, err := post(ctx, gw, "hi", true)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	cancel()
	select {
	case <-cancelled:
	case <-time.After(testTimeout / 2):
		t.Fatal("provider request was not cancelled")
	}
}

func TestBrokenStreamsReportAnError(t *testing.T) {
	for name, after := range map[string]string{"ends early": "", "invalid JSON": "data: {oops\n\ndata: [DONE]\n\n"} {
		t.Run(name, func(t *testing.T) {
			gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
				startEvents(w, r)
				sendEvent(w, "one", "null")
				_, _ = io.WriteString(w, after)
			})
			resp, err := post(testContext(t), gw, "hi", true)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if text, done, failed := readStream(resp.Body); text != "one" || done || !failed {
				t.Fatalf("text %q, done %v, failed %v", text, done, failed)
			}
		})
	}
}

// Every user's email becomes [EMAIL_1], so mixing up requests would show here.
func TestConcurrentUsersGetTheirOwnValues(t *testing.T) {
	gw := startGateway(t, func(w http.ResponseWriter, r *http.Request) {
		startEvents(w, r)
		sendEvent(w, "[EMAIL", "null")
		time.Sleep(5 * time.Millisecond)
		sendEvent(w, "_1]", `"stop"`)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	})
	ctx := testContext(t)
	var wg sync.WaitGroup
	for i := range 30 {
		wg.Go(func() {
			email := fmt.Sprintf("user%d@example.com", i)
			resp, err := post(ctx, gw, email, true)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if text, _, _ := readStream(resp.Body); text != email {
				t.Errorf("got %q, want %q", text, email)
			}
		})
	}
	wg.Wait()
}
