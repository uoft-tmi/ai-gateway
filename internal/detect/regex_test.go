package detect

import (
	"context"
	"strings"
	"testing"
)

func TestRegex(t *testing.T) {
	// Fake values, assembled here so secret scanners don't flag this file.
	tests := []struct {
		name, value, category string
	}{
		{"email", "jane.smith@example.com", "email"},
		{"non-ASCII email", "zoë@example.com", "email"},
		{"API key", "sk-" + strings.Repeat("x", 24), "credential"},
		{"AWS key ID", "AKIA" + strings.Repeat("X", 16), "credential"},
		{"GitHub token", "ghp_" + strings.Repeat("x", 36), "credential"},
		{"private key", "-----BEGIN " + "RSA PRIVATE KEY-----", "credential"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := "Zoë 👋 " + tt.value + " now"
			got, err := Regex{}.Detect(context.Background(), text)
			if err != nil || len(got) != 1 {
				t.Fatalf("got %d findings, err %v", len(got), err)
			}
			if got[0].Category != tt.category || text[got[0].Start:got[0].End] != tt.value {
				t.Fatalf("wrong category or position: %+v", got[0])
			}
		})
	}
}

func TestRegexCleanText(t *testing.T) {
	got, err := Regex{}.Detect(context.Background(), "Summarize the Q3 report")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %d findings, err %v", len(got), err)
	}
}

func TestRegexCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Regex{}).Detect(ctx, "hello"); err == nil {
		t.Fatal("want an error, so the text is not forwarded")
	}
}

// BenchmarkRegexLongInput covers a full-size request with no match.
func BenchmarkRegexLongInput(b *testing.B) {
	text := strings.Repeat("a", 1<<20)
	for b.Loop() {
		if _, err := (Regex{}).Detect(context.Background(), text); err != nil {
			b.Fatal(err)
		}
	}
}
