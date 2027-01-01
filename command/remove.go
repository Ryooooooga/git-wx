package command

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
	"github.com/Ryooooooga/git-wx/utils/opt"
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
// the branch too with opt.DeleteBranch. Without branch, it removes the worktree of the current directory.
func (c *RemoveCommand) RunRemove(ctx context.Context, branchOpt opt.Opt[string], opt RemoveOpt) error {
	repo, cwd, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	var worktreeDir string
	branch, ok := branchOpt.Unwrap()
	if !ok {
		worktreeDir, branch, err = c.currentWorktree(ctx, repo, cwd, opt)
		if err != nil {
			return err
		}
	} else {
		worktreeDir = repo.WorktreeDir(branch)
		if _, err := os.Stat(worktreeDir); err != nil {
			return fmt.Errorf("no worktree at %s: %w", worktreeDir, err)
		}
	}

	// git and tmux fail in a current directory that is gone, so leave the worktree before removing it.
	if err := leaveDir(cwd, worktreeDir, repo.ProjectDir); err != nil {
		return err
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

// currentWorktree returns the directory of the worktree cwd is in and the name of its windows, which
// is its branch.
func (c *RemoveCommand) currentWorktree(
	ctx context.Context,
	repo *repositories.Repository,
	cwd string,
	opt RemoveOpt,
) (string, string, error) {
	wt, ok, err := currentWorktree(ctx, c.git, repo.BareDir(), cwd)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("%s is not in a worktree of %s", cwd, repo.Name())
	}

	// The empty parents are removed up to the project directory, so the worktree must be in it.
	if rel, err := filepath.Rel(repo.ProjectDir, wt.Dir); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", "", fmt.Errorf("the worktree %s is not in %s", wt.Dir, repo.ProjectDir)
	}

	// Without a branch, there is nothing to delete, and the window is named after the directory.
	if wt.Branch == "" && opt.DeleteBranch {
		return "", "", fmt.Errorf("HEAD of the worktree %s is detached", wt.Dir)
	}

	return wt.Dir, worktreeName(repo, wt), nil
}

// leaveDir changes the current directory cwd to dest if cwd is dir or in it. cwd must have its
// symlinks resolved.
func leaveDir(cwd string, dir string, dest string) error {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve %s: %w", dir, err)
	}
	if cwd != resolved && !strings.HasPrefix(cwd, resolved+string(filepath.Separator)) {
		return nil
	}

	if err := os.Chdir(dest); err != nil {
		return fmt.Errorf("failed to change the current directory to %s: %w", dest, err)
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
