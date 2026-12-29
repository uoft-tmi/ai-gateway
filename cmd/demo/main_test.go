package main

import (
	"strings"
	"testing"
)

func TestDemo(t *testing.T) {
	tests := []struct {
		name string
		step step
		want []string
	}{
		{"email", step{"known app", true, "Write to jane@example.com"}, []string{"  Write to [EMAIL_1]\n", "Here is a draft to jane@example.com:"}},
		{"credential", step{"known app", true, "key sk-" + strings.Repeat("x", 24)}, []string{"(nothing)", "403 Forbidden"}},
		{"no key", step{"unknown app", false, "hello"}, []string{"(nothing)", "401 Unauthorized"}},
		{"clean", step{"known app", true, "hello"}, []string{"  hello\n\nYOU GOT BACK\n  This is a canned reply."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			if err := run(&out, tt.step, 0); err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in:\n%s", want, out.String())
				}
			}
		})
	}
}
