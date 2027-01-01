package command

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
)

// currentRepository returns the repository of the current directory, which is its project directory
// or in it, such as one of its worktrees, and the current directory with symlinks resolved.
func currentRepository(ctx context.Context, cfg config.Config) (*repositories.Repository, string, error) {
	rootDir, err := cfg.RootDir(ctx)
	if err != nil {
		return nil, "", err
	}
	rootDir, err = filepath.EvalSymlinks(rootDir)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve the root directory: %w", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, "", fmt.Errorf("failed to get the current directory: %w", err)
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return nil, "", fmt.Errorf("failed to resolve the current directory: %w", err)
	}

	repo, err := repositories.FromDir(rootDir, cwd)
	if err != nil {
		return nil, "", err
	}

	return repo, cwd, nil
}

// currentWorktree returns the worktree cwd is in, or false if it is in none.
func currentWorktree(ctx context.Context, g git.Git, bareDir string, cwd string) (git.Worktree, bool, error) {
	worktrees, err := g.Worktrees(ctx, bareDir)
	if err != nil {
		return git.Worktree{Dir: "", Branch: ""}, false, err
	}

	for _, wt := range worktrees {
		// cwd has its symlinks resolved, and git may not have resolved them in the path.
		dir, err := filepath.EvalSymlinks(wt.Dir)
		if err != nil {
			continue
		}
		if cwd == dir || strings.HasPrefix(cwd, dir+string(filepath.Separator)) {
			return wt, true, nil
		}
	}

	return git.Worktree{Dir: "", Branch: ""}, false, nil
}
