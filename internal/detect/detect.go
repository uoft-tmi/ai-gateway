// Package detect finds sensitive information in text.
package detect

import "context"

// Finding is one sensitive value. Start and End are byte offsets into the
// scanned text, with End exclusive.
type Finding struct {
	Category string
	Start    int
	End      int
}

// Detector finds sensitive information in text. An error means the text was not
// checked, so it must not be forwarded.
type Detector interface {
	Detect(ctx context.Context, text string) ([]Finding, error)
}
