package gl

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInstallDLL_Concurrent: the test binaries of several packages install ANGLE at
// the same time, and one that read a DLL while another was writing it panicked.
func TestInstallDLL_Concurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "libegl.dll")
	data := bytes.Repeat([]byte("ANGLE"), 1<<18)

	var done atomic.Bool
	var reader sync.WaitGroup
	reader.Go(func() {
		for !done.Load() {
			if got, err := os.ReadFile(path); err == nil && !bytes.Equal(got, data) {
				t.Errorf("read a partly written DLL: %d of %d bytes", len(got), len(data))
				return
			}
		}
	})

	var writers sync.WaitGroup
	for range 8 {
		writers.Go(func() {
			for range 10 {
				assert.NoError(t, installDLL(path, data))
			}
		})
	}
	writers.Wait()
	done.Store(true)
	reader.Wait()

	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, files, 1, "temporary files must not stay behind")
}

func TestInstallDLL_ReplacesDifferentContents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "libegl.dll")
	require.NoError(t, os.WriteFile(path, []byte("cut sho"), 0o600))
	require.NoError(t, installDLL(path, []byte("complete")))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "complete", string(got))
}
