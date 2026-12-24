package attachment_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/server/internal/attachment"
)

func TestStore(t *testing.T) {
	t.Run("an attachment that fills the room is stored whole", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "card.png")

		size, err := attachment.Store(dest, strings.NewReader("PNG"), 3)

		require.NoError(t, err, "expected an attachment of exactly room bytes to be stored")
		require.Equal(t, 3, size, "expected the size of the stored attachment")
		stored, err := os.ReadFile(dest)
		require.NoError(t, err, "expected to read the stored attachment")
		require.Equal(t, "PNG", string(stored), "expected the file to hold the reader's bytes")
	})

	t.Run("the stored file is its owner's alone", func(t *testing.T) {
		// With no umask the file gets the mode it was made with.
		umask := syscall.Umask(0)
		t.Cleanup(func() { syscall.Umask(umask) })
		dest := filepath.Join(t.TempDir(), "card.png")

		_, err := attachment.Store(dest, strings.NewReader("PNG"), 3)

		require.NoError(t, err, "expected the attachment to be stored")
		info, err := os.Stat(dest)
		require.NoError(t, err, "expected to look at the stored attachment")
		require.Equal(t, fs.FileMode(0o600), info.Mode(), "expected a file only its owner reads and writes")
	})

	t.Run("a file already there is not written over", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "card.png")
		require.NoError(t, os.WriteFile(dest, []byte("EARLIER"), 0o600), "expected the earlier file to be written")

		_, err := attachment.Store(dest, strings.NewReader("PNG"), 3)

		require.ErrorIs(t, err, fs.ErrExist, "expected a file already there to be refused")
		stored, err := os.ReadFile(dest)
		require.NoError(t, err, "expected to read the earlier file")
		require.Equal(t, "EARLIER", string(stored), "expected the earlier file unchanged")
	})

	t.Run("one byte more than the room is too large", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "card.png")

		_, err := attachment.Store(dest, strings.NewReader("PNG"), 2)

		require.ErrorIs(t, err, attachment.ErrTooLarge, "expected room+1 bytes to be refused as too large")
	})

	t.Run("a failure names the attachment but not where it was going", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "missing")
		dest := filepath.Join(dir, "card.png")

		_, err := attachment.Store(dest, strings.NewReader("PNG"), 10)

		var storeErr *attachment.StoreError
		require.ErrorAs(t, err, &storeErr, "expected a StoreError storing into a folder that does not exist")
		require.ErrorIs(t, err, fs.ErrNotExist, "expected the cause to stay reachable")
		require.ErrorContains(t, err, "card.png", "expected the error to name the attachment")
		require.NotContains(t, err.Error(), dir, "expected the error not to name the folder")
		require.NotContains(t, err.Error(), dest, "expected the error not to name where it was going")
	})
}
