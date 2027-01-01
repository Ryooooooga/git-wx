package command

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/tmux"
)

type RemoveOpt struct {
	// Force removes the worktree even if it has changes, and the branch even if it is not merged.
	Force bool
	// DeleteBranch deletes the branch as well.
	DeleteBranch bool
}

type RemoveCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewRemoveCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *RemoveCommand {
	return &RemoveCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunRemove removes the worktree of branch from the repository of the current directory, and the
// parents that add created for it and that are left empty, and closes its tmux windows. It deletes
// the branch too with opt.DeleteBranch.
func (c *RemoveCommand) RunRemove(ctx context.Context, branch string, opt RemoveOpt) error {
	repo, _, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	worktreeDir := repo.WorktreeDir(branch)
	if _, err := os.Stat(worktreeDir); err != nil {
		return fmt.Errorf("no worktree at %s: %w", worktreeDir, err)
	}

	bareDir := repo.BareDir()
	if err := c.git.RemoveWorktree(ctx, bareDir, worktreeDir, git.RemoveWorktreeOpt{
		Force: opt.Force,
	}); err != nil {
		return err
	}

	// The worktree of a branch such as feature/foo is in its own directory feature.
	removeEmptyDirs(parentsUnder(repo.ProjectDir, worktreeDir))

	c.log.InfoContext(ctx, worktreeDir)

	// git refuses to delete a branch checked out in a worktree, so it goes after the worktree. The
	// windows are closed even if it fails, as the worktree is gone.
	var branchErr error
	if opt.DeleteBranch {
		branchErr = c.git.DeleteBranch(ctx, bareDir, branch, git.DeleteBranchOpt{
			Force: opt.Force,
		})
	}

	// This may close the window this runs in, so it comes last.
	if err := CloseWindows(ctx, c.tmux, repo, branch); err != nil {
		c.log.WarnContext(ctx, "failed to close the windows", slog.Any("err", err))
	}

	return branchErr
}

// parentsUnder returns the ancestors of dir below root, deepest first.
func parentsUnder(root string, dir string) []string {
	var dirs []string
	for parent := filepath.Dir(dir); parent != root && parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		dirs = append(dirs, parent)
	}
	return dirs
}
