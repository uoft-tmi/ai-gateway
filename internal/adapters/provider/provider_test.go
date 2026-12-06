package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/uoft-tmi/ai-gateway/internal/ports"
)

var request = ports.Request{Model: "mock", Messages: []ports.Message{{Role: "user", Content: "hello"}}}

func TestCompleteSendsRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got ports.Request
		err := json.NewDecoder(r.Body).Decode(&got)
		if err != nil || r.URL.Path != "/v1/chat/completions" || !reflect.DeepEqual(got, request) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()

	reply, err := NewOpenAICompatible(srv.URL+"/", srv.Client()).Complete(context.Background(), request)
	if err != nil || string(reply) != `{"ok":true}` {
		t.Fatalf("reply %q, err %v", reply, err)
	}
}

func TestCompleteErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"error status", http.StatusInternalServerError, `{}`},
		{"invalid JSON", http.StatusOK, `oops`},
		{"empty reply", http.StatusOK, ``},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			if _, err := NewOpenAICompatible(srv.URL, srv.Client()).Complete(context.Background(), request); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}
