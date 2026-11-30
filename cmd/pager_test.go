package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenPager(t *testing.T) {
	t.Run("never and non-tty auto bypass pager", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		w, closeFn, paged, err := openPager("never", "cat", true, &stdout, &stderr)
		require.NoError(t, err)
		assert.False(t, paged)
		assert.Equal(t, &stdout, w)
		require.NoError(t, closeFn())

		w, closeFn, paged, err = openPager("auto", "cat", false, &stdout, &stderr)
		require.NoError(t, err)
		assert.False(t, paged)
		assert.Equal(t, &stdout, w)
		require.NoError(t, closeFn())
	})

	t.Run("invalid mode returns error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		_, _, _, err := openPager("bogus", "cat", true, &stdout, &stderr)
		require.Error(t, err)
	})

	t.Run("always pipes ANSI output through pager", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		w, closeFn, paged, err := openPager("always", "cat", false, &stdout, &stderr)
		require.NoError(t, err)
		assert.True(t, paged)

		_, err = io.WriteString(w, "\x1b[32mhello\x1b[0m\n")
		require.NoError(t, err)
		require.NoError(t, closeFn())

		assert.Equal(t, "\x1b[32mhello\x1b[0m\n", stdout.String())
	})

	t.Run("sets LESS=FRX when unset", func(t *testing.T) {
		t.Setenv("LESS", "")
		var stdout, stderr bytes.Buffer
		w, closeFn, _, err := openPager("always", "printenv LESS", false, &stdout, &stderr)
		require.NoError(t, err)
		_, _ = io.WriteString(w, "\n")
		require.NoError(t, closeFn())
		assert.Equal(t, "FRX\n", stdout.String())
	})

	t.Run("bypasses pager for sixel output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		w, closeFn, _, err := openPager("always", "nonexistent-pager-cmd", false, &stdout, &stderr)
		require.NoError(t, err)

		sixel := "\x1bP0;0;8q\"1;1;1;1#0;2;0;0;0#0~\x1b\\\n"
		_, err = io.WriteString(w, sixel)
		require.NoError(t, err)
		require.NoError(t, closeFn())
		assert.Equal(t, sixel, stdout.String())
	})

	t.Run("early pager exit yields EPIPE and clean close", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		w, closeFn, _, err := openPager("always", "true", false, &stdout, &stderr)
		require.NoError(t, err)

		chunk := bytes.Repeat([]byte("a"), 64*1024)
		var writeErr error
		for range 64 {
			if _, writeErr = w.Write(chunk); writeErr != nil {
				break
			}
		}
		assert.ErrorIs(t, writeErr, syscall.EPIPE)
		require.NoError(t, closeFn())
	})
}

func TestHasImageFile(t *testing.T) {
	dir := t.TempDir()
	txt := filepath.Join(dir, "a.txt")
	png := filepath.Join(dir, "b.png")
	require.NoError(t, os.WriteFile(txt, []byte("hello world\n"), 0o644))
	require.NoError(t, os.WriteFile(png, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, 0o644))

	assert.False(t, hasImageFile([]string{txt}))
	assert.True(t, hasImageFile([]string{txt, png}))
	assert.False(t, hasImageFile([]string{filepath.Join(dir, "missing")}))
}
