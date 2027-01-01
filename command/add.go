package command

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
)

type AddCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewAddCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *AddCommand {
	return &AddCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunAdd adds a worktree of branch to the repository of the current directory.
func (c *AddCommand) RunAdd(ctx context.Context, branch string, session SessionMode) error {
	repo, cwd, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	worktreeDir, err := c.createWorktree(ctx, repo, branch, cwd)
	if err != nil {
		return err
	}

	c.log.InfoContext(ctx, worktreeDir)

	if err := OpenWindow(ctx, c.tmux, repo, branch, session); err != nil {
		c.log.WarnContext(ctx, "failed to open the window", slog.Any("err", err))
	}

	return nil
}

// createWorktree adds the worktree of branch and returns its directory. If it fails, it removes the
// directory and the parents it created.
func (c *AddCommand) createWorktree(ctx context.Context, repo *repositories.Repository, branch string, cwd string) (string, error) {
	worktreeDir := repo.WorktreeDir(branch)
	_, err := WithDirCleanup(worktreeDir, func() (struct{}, error) {
		return struct{}{}, c.addWorktree(ctx, repo, branch, worktreeDir, cwd)
	})
	if err != nil {
		return "", err
	}

	return worktreeDir, nil
}

// addWorktree adds a worktree of branch: the local branch if it exists, a new branch tracking the
// remote branch if that exists, or otherwise a new branch from the HEAD of the worktree cwd is in.
func (c *AddCommand) addWorktree(ctx context.Context, repo *repositories.Repository, branch string, worktreeDir string, cwd string) error {
	bareDir := repo.BareDir()
	origin := git.RemoteOrigin

	// The remote may not exist yet, as for a repository made with init.
	if err := c.git.Fetch(ctx, bareDir, origin); err != nil {
		c.log.WarnContext(ctx, "failed to fetch", slog.String("remote", origin), slog.Any("err", err))
	}

	exists, err := c.git.BranchExists(ctx, bareDir, branch)
	if err != nil {
		return err
	}
	if exists {
		return c.git.AddWorktree(ctx, bareDir, branch, worktreeDir, git.AddWorktreeOpt{
			Orphan:     false,
			NoCheckout: false,
		})
	}

	remoteExists, err := c.git.RemoteBranchExists(ctx, bareDir, origin, branch)
	if err != nil {
		return err
	}
	if remoteExists {
		return c.git.AddWorktreeNewBranch(ctx, bareDir, branch, worktreeDir, git.NewBranchOpt{
			StartPoint: git.RemoteBranch(origin, branch),
			Track:      true,
		})
	}

	startPoint, ok, err := c.startPoint(ctx, bareDir, cwd)
	if err != nil {
		return err
	}
	if !ok {
		// The start point has no commit yet.
		return c.git.AddWorktree(ctx, bareDir, branch, worktreeDir, git.AddWorktreeOpt{
			Orphan:     true,
			NoCheckout: false,
		})
	}

	return c.git.AddWorktreeNewBranch(ctx, bareDir, branch, worktreeDir, git.NewBranchOpt{
		StartPoint: startPoint,
		Track:      false,
	})
}

// startPoint returns where a new branch starts: the HEAD of the worktree cwd is in, or the default
// branch outside worktrees, such as in the project directory. It returns false if that has no
// commit.
func (c *AddCommand) startPoint(ctx context.Context, bareDir string, cwd string) (string, bool, error) {
	worktreeDir, ok, err := c.currentWorktree(ctx, bareDir, cwd)
	if err != nil {
		return "", false, err
	}
	if !ok {
		return c.defaultStartPoint(ctx, bareDir)
	}

	return c.git.HeadCommit(ctx, worktreeDir)
}

// currentWorktree returns the directory of the worktree cwd is in, or false if it is in none.
func (c *AddCommand) currentWorktree(ctx context.Context, bareDir string, cwd string) (string, bool, error) {
	worktrees, err := c.git.Worktrees(ctx, bareDir)
	if err != nil {
		return "", false, err
	}

	for _, wt := range worktrees {
		// cwd has its symlinks resolved, and git may not have resolved them in the path.
		dir, err := filepath.EvalSymlinks(wt.Dir)
		if err != nil {
			continue
		}
		if cwd == dir || strings.HasPrefix(cwd, dir+string(filepath.Separator)) {
			return wt.Dir, true, nil
		}
	}

	return "", false, nil
}

// defaultStartPoint returns where a new branch starts: the default branch of the remote if it
// exists, as it is the most recent, or the local default branch. It returns false if neither has a
// commit.
func (c *AddCommand) defaultStartPoint(ctx context.Context, bareDir string) (string, bool, error) {
	origin := git.RemoteOrigin

	head, err := c.git.HeadBranch(ctx, bareDir)
	if err != nil {
		return "", false, err
	}

	remoteExists, err := c.git.RemoteBranchExists(ctx, bareDir, origin, head)
	if err != nil {
		return "", false, err
	}
	if remoteExists {
		return git.RemoteBranch(origin, head), true, nil
	}

	exists, err := c.git.BranchExists(ctx, bareDir, head)
	if err != nil {
		return "", false, err
	}
	if exists {
		return head, true, nil
	}

	return "", false, nil
}
