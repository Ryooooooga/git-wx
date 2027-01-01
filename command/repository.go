package command

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/repositories"
)

// currentRepository returns the repository of the current directory, which is its project directory
// or in it, such as one of its worktrees.
func currentRepository(ctx context.Context, cfg config.Config) (*repositories.Repository, error) {
	rootDir, err := cfg.RootDir(ctx)
	if err != nil {
		return nil, err
	}
	rootDir, err = filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the root directory: %w", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get the current directory: %w", err)
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the current directory: %w", err)
	}

	return repositories.FromDir(rootDir, cwd)
}
