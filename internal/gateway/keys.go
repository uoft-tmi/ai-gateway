package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var validKeyID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Keys maps the SHA-256 hash of each gateway key to its ID, the name used for
// the caller in limits and logs. A plain hash is enough because NewKey makes
// keys too random to guess. With no keys, every caller is rejected.
type Keys map[[sha256.Size]byte]string

// NewKey returns a random gateway key, and the entry that lets ParseKeys
// recognise it. Only the entry should be stored.
func NewKey(id string) (key, entry string, err error) {
	if !validKeyID.MatchString(id) {
		return "", "", errors.New("key ID must be 1 to 64 letters, digits, dashes or underscores")
	}
	key = "gw_" + rand.Text()
	return key, fmt.Sprintf("%s:%x", id, sha256.Sum256([]byte(key))), nil
}

// ParseKeys reads comma-separated entries of the form id:hash. An ID may have
// several keys, so that a key can be replaced without downtime.
func ParseKeys(s string) (Keys, error) {
	keys := Keys{}
	for i, entry := range strings.Split(s, ",") {
		// Errors leave out the entry, in case it holds a real key.
		id, hash, _ := strings.Cut(strings.TrimSpace(entry), ":")
		if !validKeyID.MatchString(id) {
			return nil, fmt.Errorf("key entry %d: missing or invalid ID", i+1)
		}
		b, err := hex.DecodeString(hash)
		if err != nil || len(b) != sha256.Size {
			return nil, fmt.Errorf("key entry %d: hash must be 64 hex characters", i+1)
		}
		sum := [sha256.Size]byte(b)
		if _, ok := keys[sum]; ok {
			return nil, fmt.Errorf("key entry %d: duplicate hash", i+1)
		}
		keys[sum] = id
	}
	return keys, nil
}

// identify returns the ID of the caller's key, sent as a bearer token.
func (k Keys) identify(r *http.Request) (id string, ok bool) {
	scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	id, ok = k[sha256.Sum256([]byte(strings.TrimSpace(key)))]
	return id, ok
}
