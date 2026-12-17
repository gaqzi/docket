package server

import (
	"path/filepath"
	"strings"
	"testing"
)

// No black-box path can make store fail: the staging folder is made by the
// server and names within a report cannot collide, so this is in-package.
func TestStore_a_failure_names_the_attachment_but_not_where_it_was_going(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	dest := filepath.Join(dir, "card.png")

	_, err := store(dest, strings.NewReader("PNG"), 10)

	if err == nil {
		t.Fatal("expected an error storing into a folder that does not exist")
	}
	if !strings.Contains(err.Error(), "card.png") {
		t.Fatalf("expected the error to name card.png, got %q", err)
	}
	for _, leak := range []string{dir, dest} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("expected the error not to contain %q, got %q", leak, err)
		}
	}
}
