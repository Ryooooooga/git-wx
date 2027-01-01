package command

import (
	"context"
	"log/slog"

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
	repo, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	worktreeDir := repo.WorktreeDir(branch)
	_, err = WithDirCleanup(worktreeDir, func() (struct{}, error) {
		return struct{}{}, c.addWorktree(ctx, repo, branch, worktreeDir)
	})
	if err != nil {
		return err
	}

	c.log.InfoContext(ctx, worktreeDir)

	if err := OpenWindow(ctx, c.tmux, repo, branch, session); err != nil {
		c.log.WarnContext(ctx, "failed to open the window", slog.Any("err", err))
	}

	return nil
}

// addWorktree adds a worktree of branch: the local branch if it exists, a new branch tracking the
// remote branch if that exists, or otherwise a new branch from the default branch.
func (c *AddCommand) addWorktree(ctx context.Context, repo *repositories.Repository, branch string, worktreeDir string) error {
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
			Orphan: false,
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

	startPoint, ok, err := c.defaultStartPoint(ctx, bareDir)
	if err != nil {
		return err
	}
	if !ok {
		// The default branch has no commit yet.
		return c.git.AddWorktree(ctx, bareDir, branch, worktreeDir, git.AddWorktreeOpt{
			Orphan: true,
		})
	}

	return c.git.AddWorktreeNewBranch(ctx, bareDir, branch, worktreeDir, git.NewBranchOpt{
		StartPoint: startPoint,
		Track:      false,
	})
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
