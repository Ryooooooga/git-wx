package command

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WithDirCleanup runs f, which is to create dir, after creating the parent of dir. It fails if dir
// already exists. If f fails, it removes dir and the parents it created, so that nothing is left.
func WithDirCleanup[T any](dir string, f func() (T, error)) (T, error) {
	var zero T
	if _, err := os.Stat(dir); err == nil {
		return zero, fmt.Errorf("%s already exists", dir)
	}

	parent := filepath.Dir(dir)
	createdParents := missingDirs(parent)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		removeEmptyDirs(createdParents)
		return zero, fmt.Errorf("failed to create %s: %w", parent, err)
	}

	result, err := f()
	if err != nil {
		rmErr := os.RemoveAll(dir)
		removeEmptyDirs(createdParents)
		return zero, errors.Join(err, rmErr)
	}

	return result, nil
}

// missingDirs returns dir and its ancestors that do not exist, deepest first: the directories
// os.MkdirAll(dir) creates.
func missingDirs(dir string) []string {
	var dirs []string
	for {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			return dirs
		}
		dirs = append(dirs, dir)

		parent := filepath.Dir(dir)
		if parent == dir {
			return dirs
		}
		dir = parent
	}
}

// removeEmptyDirs removes dirs in order, deepest first. It stops at the first one it cannot remove,
// such as one that something else has been put in since, as its ancestors are not empty either.
func removeEmptyDirs(dirs []string) {
	for _, dir := range dirs {
		if err := os.Remove(dir); err != nil {
			return
		}
	}
}
