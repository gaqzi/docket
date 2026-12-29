package session

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	mathrand "math/rand"
	"strings"

	petname "github.com/dustinkirkland/golang-petname"
)

// TabLabelOf returns two words and 4 hex digits, such as "shy-savanna-3f2a",
// made from the SHA-256 of start, the text that is the same for every try of
// one start, so that every try names its tab alike.
func TabLabelOf(start string) string {
	sum := sha256.Sum256([]byte(start))
	seed := int64(binary.BigEndian.Uint64(sum[2:]))
	words := petname.New(mathrand.New(mathrand.NewSource(seed)))
	return fmt.Sprintf("%s-%x", words.Generate(2, "-"), sum[:2])
}

// NewID returns the id to start a Claude session with in the tab of tabLabel: a
// random version 4 UUID, another each time, that begins with the hex digits the
// label ends with, so that the one is found by the other.
func NewID(tabLabel string) string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	// Up to 4 bytes, as a label from before the words ends with; the version and
	// the variant come after them.
	digits, err := hex.DecodeString(tabLabel[strings.LastIndex(tabLabel, "-")+1:])
	if err == nil && len(digits) <= 4 {
		copy(b[:], digits)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
