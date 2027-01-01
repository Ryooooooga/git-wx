package command

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func WithDirCleanup[T any](dir string, f func() (T, error)) (T, error) {
	var zero T
	if _, err := os.Stat(dir); err == nil {
		return zero, fmt.Errorf("%s already exists", dir)
	}

	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return zero, fmt.Errorf("failed to create %s: %w", parent, err)
	}

	result, err := f()
	if err != nil {
		rmErr := os.RemoveAll(dir)
		return zero, errors.Join(err, rmErr)
	}

	return result, nil
}
