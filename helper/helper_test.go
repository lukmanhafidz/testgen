package helper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListNonTestGoFiles(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	require.NoError(t, os.MkdirAll(subDir, 0755))

	for _, rel := range []string{
		"usecase.go",
		"order.go",
		"order_test.go",
		"readme.txt",
		filepath.Join("sub", "inner.go"),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte("package p\n"), 0644))
	}

	got, err := ListNonTestGoFiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(dir, "order.go"),
		filepath.Join(dir, "usecase.go"),
	}, got)
}
