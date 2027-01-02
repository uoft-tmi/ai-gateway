package benchmark

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/uoft-tmi/ai-gateway/internal/gateway"
)

func TestLoadComputesOffsets(t *testing.T) {
	data := `{"text": "cc a@b.com, reply to a@b.com", "findings": [` +
		`{"category": "email", "value": "a@b.com"}, {"category": "email", "value": "a@b.com"}]}` + "\n" +
		`{"text": "Zoë 👋 x@y.ca", "findings": [{"category": "email", "value": "x@y.ca"}]}` + "\n" +
		`{"text": "nothing here", "findings": []}`
	cases, err := Load(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 3 {
		t.Fatalf("got %d cases, want 3", len(cases))
	}
	want := []gateway.Finding{{Category: "email", Start: 3, End: 10}, {Category: "email", Start: 21, End: 28}}
	if got := cases[0].Want; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("repeated value: got %+v, want %+v", got, want)
	}
	// "Zoë 👋 " is 10 bytes: ë is 2 bytes and the emoji is 4.
	if got := cases[1].Want; len(got) != 1 || got[0] != (gateway.Finding{Category: "email", Start: 10, End: 16}) {
		t.Fatalf("non-ASCII text: got %+v", got)
	}
	if len(cases[2].Want) != 0 {
		t.Fatalf("clean text: got %+v", cases[2].Want)
	}
}

func TestLoadRejectsBadLabels(t *testing.T) {
	for name, data := range map[string]string{
		"value not in text": `{"text": "hello", "findings": [{"category": "email", "value": "a@b.com"}]}`,
		"too many repeats":  `{"text": "a@b.com", "findings": [{"category": "email", "value": "a@b.com"}, {"category": "email", "value": "a@b.com"}]}`,
		"missing category":  `{"text": "a@b.com", "findings": [{"value": "a@b.com"}]}`,
		"invalid JSON":      `{"text": `,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(strings.NewReader(data)); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

// fixed returns the same findings for every text.
type fixed []gateway.Finding

func (f fixed) Detect(context.Context, string) ([]gateway.Finding, error) { return f, nil }

func TestRunScoresExactPartialAndFalsePositives(t *testing.T) {
	cases := []Case{{Want: []gateway.Finding{
		{Category: "email", Start: 0, End: 10},        // exact hit
		{Category: "card_number", Start: 20, End: 39}, // only partly covered
		{Category: "phone", Start: 50, End: 62},       // missed entirely
	}}}
	d := fixed{
		{Category: "email", Start: 0, End: 10},
		{Category: "card_number", Start: 20, End: 34},
		{Category: "phone", Start: 70, End: 82}, // no label here: false positive
	}
	r, err := Run(context.Background(), d, cases)
	if err != nil {
		t.Fatal(err)
	}
	check := func(cat string, want Counts) {
		t.Helper()
		if got := *r.ByCategory[cat]; got != want {
			t.Errorf("%s: got %+v, want %+v", cat, got, want)
		}
	}
	check("email", Counts{Expected: 1, Detected: 1, Hits: 1})
	check("card_number", Counts{Expected: 1, Detected: 1, Partial: 1})
	check("phone", Counts{Expected: 1, Detected: 1})
}

type failing struct{}

func (failing) Detect(context.Context, string) ([]gateway.Finding, error) {
	return nil, errors.New("boom")
}

func TestRunFailsOnDetectorError(t *testing.T) {
	if _, err := Run(context.Background(), failing{}, []Case{{Text: "x"}}); err == nil {
		t.Fatal("want an error, not a partial report")
	}
}

// TestDataLoads checks that every label in the real test set is found in its
// text, so a typo in the data fails CI instead of skewing the report.
func TestDataLoads(t *testing.T) {
	f, err := os.Open("../../testdata/detection.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cases, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("test set is empty")
	}
	if _, err := Run(context.Background(), gateway.Regex{}, cases); err != nil {
		t.Fatal(err)
	}
}
