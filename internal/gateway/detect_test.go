package gateway

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestRegexCategories(t *testing.T) {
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
		{"send it to first_last+tag@example.org.", []string{"first_last+tag@example.org"}},
		{"cc a@b.com and c@d.ca", []string{"a@b.com", "c@d.ca"}},
		{"follow me @handle", nil},
		{"user@localhost", nil},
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

func TestRegexCards(t *testing.T) {
	// Public test card numbers, not real cards.
	tests := []struct {
		text string
		want []string
	}{
		{"card 4111111111111111 thanks", []string{"4111111111111111"}},
		{"card 4111 1111 1111 1111 thanks", []string{"4111 1111 1111 1111"}},
		{"card 4111-1111-1111-1111 thanks", []string{"4111-1111-1111-1111"}},
		{"amex 378282246310005", []string{"378282246310005"}},
		{"one digit off 4111111111111112", nil},
		{"order 1234567890123", nil},
		{"call 416-555-0199", nil},
		{"id 41111111111111110000000", nil},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			findings, err := Regex{}.Detect(context.Background(), tt.text)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range findings {
				if f.Category == "card_number" {
					got = append(got, tt.text[f.Start:f.End])
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLuhnValid(t *testing.T) {
	tests := []struct {
		digits string
		want   bool
	}{
		{"4111111111111111", true},
		{"79927398713", true},
		{"4111111111111112", false},
		{"411111111111111", false},
		{"4111 1111 1111 1111", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.digits, func(t *testing.T) {
			if got := luhnValid(tt.digits); got != tt.want {
				t.Errorf("luhnValid(%q) = %v, want %v", tt.digits, got, tt.want)
			}
		})
	}
}

func TestRegexPhones(t *testing.T) {
	// 555 numbers are reserved for fiction.
	tests := []struct {
		text string
		want []string
	}{
		{"call 416-555-0199 today", []string{"416-555-0199"}},
		{"call 416.555.0199", []string{"416.555.0199"}},
		{"call 416 555 0199", []string{"416 555 0199"}},
		{"call (416) 555-0199", []string{"(416) 555-0199"}},
		{"call +1 416-555-0199", []string{"+1 416-555-0199"}},
		{"call +1-416-555-0199", []string{"+1-416-555-0199"}},
		{"id 4165550199", nil},
		{"code 123-555-0199", nil},
		{"code 416-155-0199", nil},
		{"date 2027-01-01", nil},
		{"version 4.16.555.0199", nil},
		{"order 41655501991234", nil},
		{"card 4111 1111 1111 1111", nil},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			findings, err := Regex{}.Detect(context.Background(), tt.text)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range findings {
				if f.Category == "phone" {
					got = append(got, tt.text[f.Start:f.End])
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
