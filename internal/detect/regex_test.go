package detect

import (
	"context"
	"slices"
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

func TestRegexEmails(t *testing.T) {
	tests := []struct {
		text string
		want []string
	}{
		{"my email is a@b.com, reply soon", []string{"a@b.com"}},
		{"contact j.doe@mail.utoronto.ca today", []string{"j.doe@mail.utoronto.ca"}},
		{"send it to first_last+tag@example.org.", []string{"first_last+tag@example.org"}},
		{"cc a@b.com and c@d.ca", []string{"a@b.com", "c@d.ca"}},
		{"follow me @handle", nil},
		{"user@localhost", nil},
		{"my email isn't working", nil},
		{"version a@b.1", nil},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			findings, err := Regex{}.Detect(context.Background(), tt.text)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range findings {
				got = append(got, tt.text[f.Start:f.End])
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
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
