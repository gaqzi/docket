package notification_test

import (
	"bytes"
	"fmt"
	"testing"

	"docket/internal/notification"

	"github.com/stretchr/testify/require"
)

func TestReadKey_refuses_a_text_that_is_no_key_without_quoting_it(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		decoded    []byte
	}{
		{name: "a text that is no unpadded base64url", text: "made+up/key+text=", decoded: nil},
		{name: "a text of the wrong length", text: "bWFkZS11cC1rZXktdGV4dA", decoded: []byte("made-up-key-text")},
		{name: "a number out of the range of P-256", text: "__________________________________________8", decoded: bytes.Repeat([]byte{0xff}, 32)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := notification.ReadKey(tc.text)

			require.ErrorContains(t, err, "cannot read the signing key of the log", "expected ReadKey to refuse the text")
			requireNoPiece(t, tc.text, err.Error())
			requireNoPiece(t, fmt.Sprintf("%x", tc.decoded), err.Error())
		})
	}
}

// requireNoPiece requires that the text holds no 8 characters in a row of the
// secret.
func requireNoPiece(t *testing.T, secret, text string) {
	t.Helper()
	for i := 0; i+8 <= len(secret); i++ {
		require.NotContains(t, text, secret[i:i+8], "expected the error of ReadKey to quote no part of the key")
	}
}
