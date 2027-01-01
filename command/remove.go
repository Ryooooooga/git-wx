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
// parents that add created for it and that are left empty, and closes its tmux windows. The branch
// itself is kept.
func (c *RemoveCommand) RunRemove(ctx context.Context, branch string, force bool) error {
	repo, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	worktreeDir := repo.WorktreeDir(branch)
	if _, err := os.Stat(worktreeDir); err != nil {
		return fmt.Errorf("no worktree at %s: %w", worktreeDir, err)
	}

	if err := c.git.RemoveWorktree(ctx, repo.BareDir(), worktreeDir, git.RemoveWorktreeOpt{
		Force: force,
	}); err != nil {
		return err
	}

	// The worktree of a branch such as feature/foo is in its own directory feature.
	removeEmptyDirs(parentsUnder(repo.ProjectDir, worktreeDir))

	c.log.InfoContext(ctx, worktreeDir)

	// This may close the window this runs in, so it comes last.
	if err := CloseWindows(ctx, c.tmux, repo, branch); err != nil {
		c.log.WarnContext(ctx, "failed to close the windows", slog.Any("err", err))
	}

	return nil
}

// parentsUnder returns the ancestors of dir below root, deepest first.
func parentsUnder(root string, dir string) []string {
	var dirs []string
	for parent := filepath.Dir(dir); parent != root && parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		dirs = append(dirs, parent)
	}
	return dirs
}
