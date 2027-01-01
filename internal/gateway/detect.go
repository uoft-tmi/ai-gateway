package gateway

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
)

// Finding is one sensitive value. Start and End are byte offsets into the
// scanned text, with End exclusive.
type Finding struct {
	Category string
	Start    int
	End      int
}

// Detector finds sensitive information in text.
type Detector interface {
	Detect(ctx context.Context, text string) ([]Finding, error)
}

// patterns maps each category to a regex. If validate is set, a match only
// counts when validate returns true for the matched text.
var patterns = []struct {
	category string
	re       *regexp.Regexp
	validate func(string) bool
}{
	{"email", regexp.MustCompile(`[\p{L}\p{N}._%+-]+@(?:[\p{L}\p{N}_-]+\.)+\p{L}{2,}`), nil},
	{"credential", regexp.MustCompile(`sk-[A-Za-z0-9_-]{20,}`), nil},
	{"credential", regexp.MustCompile(`AKIA[0-9A-Z]{16}`), nil},
	{"credential", regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36}`), nil},
	{"credential", regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----`), nil},
	// 13 to 19 digits, optionally separated by single spaces or dashes.
	{"card_number", regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`), validCard},
	// North American numbers: optional +1, area code with or without
	// parentheses, then 3 and 4 digits, separated by spaces, dots or dashes.
	{"phone", regexp.MustCompile(`(?:\+1[ .-]?)?(?:\(\d{3}\)[ .-]?|\b\d{3}[ .-]?)\d{3}[ .-]?\d{4}\b`), validPhone},
}

// Regex detects emails and common credentials with regular expressions.
type Regex struct{}

// Detect implements Detector. Findings are ordered by position.
func (Regex) Detect(ctx context.Context, text string) ([]Finding, error) {
	var findings []Finding
	for _, p := range patterns {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, m := range p.re.FindAllStringIndex(text, -1) {
			if p.validate != nil && !p.validate(text[m[0]:m[1]]) {
				continue
			}
			findings = append(findings, Finding{Category: p.category, Start: m[0], End: m[1]})
		}
	}
	slices.SortFunc(findings, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	return findings, nil
}

// cardSeparators removes the separators allowed between card digits.
var cardSeparators = strings.NewReplacer(" ", "", "-", "")

// validCard reports whether a card candidate passes the Luhn check once its
// separators are removed. It filters out most long numbers that aren't cards.
func validCard(s string) bool {
	return luhnValid(cardSeparators.Replace(s))
}

// luhnValid reports whether digits, which must contain only 0-9, pass the
// Luhn checksum.
func luhnValid(digits string) bool {
	if digits == "" {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// validPhone reports whether a phone candidate is a plausible North American
// number. Area codes and exchanges can't start with 0 or 1, and bare runs of
// digits are skipped because they are usually IDs, not phone numbers.
func validPhone(s string) bool {
	if !strings.ContainsAny(s, " .-()+") {
		return false
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if len(digits) == 11 {
		digits = digits[1:] // drop the +1 country code
	}
	return len(digits) == 10 && digits[0] >= '2' && digits[3] >= '2'
}
