// Package benchmark measures how well a detector finds labelled sensitive
// values in synthetic prompts.
package benchmark

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

// Label is one sensitive value in a test prompt, as written in the data file.
type Label struct {
	Category string `json:"category"`
	Value    string `json:"value"`
}

// Case is one labelled test prompt. Want holds the expected findings as byte
// offsets, computed from the labels when the case is loaded.
type Case struct {
	Text   string  `json:"text"`
	Labels []Label `json:"findings"`
	Want   []gateway.Finding
}

// Load reads cases from JSON Lines. Each label's value is located in the text
// to get its byte offsets. A value listed more than once matches its
// occurrences in order. Load fails if a value can't be found, so a typo in the
// data can't silently turn into a wrong label.
func Load(r io.Reader) ([]Case, error) {
	var cases []Case
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for line := 1; sc.Scan(); line++ {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var c Case
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		want, err := offsets(c.Text, c.Labels)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		c.Want = want
		cases = append(cases, c)
	}
	return cases, sc.Err()
}

// offsets converts labels to findings. next records, per value, where to
// start searching, so repeated values map to successive occurrences.
func offsets(text string, labels []Label) ([]gateway.Finding, error) {
	next := map[string]int{}
	var want []gateway.Finding
	for i, l := range labels {
		if l.Category == "" || l.Value == "" {
			return nil, fmt.Errorf("label %d: category and value are required", i)
		}
		from := next[l.Value]
		idx := strings.Index(text[from:], l.Value)
		if idx < 0 {
			// Report the label's position, not its value, so the error never
			// prints sensitive-looking data.
			return nil, fmt.Errorf("label %d (%s) not found in text", i, l.Category)
		}
		start := from + idx
		end := start + len(l.Value)
		next[l.Value] = end
		want = append(want, gateway.Finding{Category: l.Category, Start: start, End: end})
	}
	return want, nil
}

// Counts holds the results for one category.
type Counts struct {
	Expected int // labelled values
	Detected int // findings the detector returned
	Hits     int // findings with the exact category and span of a label
	Partial  int // labels only partly covered by a finding of their category
}

// Recall is the share of labelled values found exactly. A partial match
// counts as a miss, because redacting part of a value still leaks the rest.
func (c Counts) Recall() float64 { return ratio(c.Hits, c.Expected) }

// Precision is the share of findings that exactly match a label.
func (c Counts) Precision() float64 { return ratio(c.Hits, c.Detected) }

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// Report is the result of a benchmark run.
type Report struct {
	ByCategory map[string]*Counts
	Cases      int
	Elapsed    time.Duration // total detection time
}

// Run detects findings in every case and scores them against the labels.
// If the detector fails, Run returns the error instead of a partial report.
func Run(ctx context.Context, d gateway.Detector, cases []Case) (Report, error) {
	r := Report{ByCategory: map[string]*Counts{}, Cases: len(cases)}
	get := func(cat string) *Counts {
		if r.ByCategory[cat] == nil {
			r.ByCategory[cat] = &Counts{}
		}
		return r.ByCategory[cat]
	}
	for i, c := range cases {
		start := time.Now()
		got, err := d.Detect(ctx, c.Text)
		r.Elapsed += time.Since(start)
		if err != nil {
			return Report{}, fmt.Errorf("case %d: %w", i+1, err)
		}
		for _, w := range c.Want {
			cnt := get(w.Category)
			cnt.Expected++
			switch {
			case slices.Contains(got, w):
				cnt.Hits++
			case slices.ContainsFunc(got, func(f gateway.Finding) bool {
				return f.Category == w.Category && f.Start < w.End && w.Start < f.End
			}):
				cnt.Partial++
			}
		}
		for _, f := range got {
			get(f.Category).Detected++
		}
	}
	return r, nil
}

// Write prints the report as a table, one row per category plus a total.
func (r Report) Write(w io.Writer) {
	cats := make([]string, 0, len(r.ByCategory))
	var total Counts
	for cat, c := range r.ByCategory {
		cats = append(cats, cat)
		total.Expected += c.Expected
		total.Detected += c.Detected
		total.Hits += c.Hits
		total.Partial += c.Partial
	}
	slices.SortFunc(cats, cmp.Compare)

	fmt.Fprintf(w, "%-14s %8s %8s %6s %7s %7s %7s %9s\n",
		"category", "expected", "detected", "hits", "partial", "missed", "recall", "precision")
	row := func(name string, c Counts) {
		fmt.Fprintf(w, "%-14s %8d %8d %6d %7d %7d %7.2f %9.2f\n", name,
			c.Expected, c.Detected, c.Hits, c.Partial, c.Expected-c.Hits, c.Recall(), c.Precision())
	}
	for _, cat := range cats {
		row(cat, *r.ByCategory[cat])
	}
	row("total", total)
	fmt.Fprintf(w, "\n%d prompts, detection took %s in total\n", r.Cases, r.Elapsed.Round(time.Microsecond))
}
