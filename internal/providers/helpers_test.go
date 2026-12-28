package providers

import (
	"os"
	"path/filepath"
	"testing"
)

func loadFixture(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", path))
	if err != nil {
		t.Fatalf("read fixture %q: %v", path, err)
	}
	return data
}

func ptr[T any](value T) *T { return &value }
