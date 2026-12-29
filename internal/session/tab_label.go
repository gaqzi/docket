package session

import (
	"crypto/sha256"
	"fmt"
)

// TabLabelOf returns "dk-" and 8 hex digits of the SHA-256 of start, the text
// that is the same for every try of one start, so that every try names its tab
// alike.
func TabLabelOf(start string) string {
	sum := sha256.Sum256([]byte(start))
	return fmt.Sprintf("dk-%x", sum[:4])
}
