// Package detect finds sensitive information in text.
package detect

// Finding is one sensitive value. Start and End are byte offsets into the
// scanned text, with End exclusive.
type Finding struct {
	Category string
	Start    int
	End      int
}
