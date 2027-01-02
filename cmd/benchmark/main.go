// Command benchmark reports how well the detector finds the labelled values
// in a synthetic test set, per category.
//
// Usage: go run ./cmd/benchmark [-data testdata/detection.jsonl]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/uoft-tmi/ai-gateway/internal/benchmark"
	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

func main() {
	path := flag.String("data", "testdata/detection.jsonl", "labelled test prompts (JSON Lines)")
	flag.Parse()

	f, err := os.Open(*path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchmark:", err)
		os.Exit(1)
	}
	defer f.Close()

	cases, err := benchmark.Load(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchmark:", err)
		os.Exit(1)
	}
	report, err := benchmark.Run(context.Background(), gateway.Regex{}, cases)
	if err != nil {
		fmt.Fprintln(os.Stderr, "benchmark:", err)
		os.Exit(1)
	}
	report.Write(os.Stdout)
}
