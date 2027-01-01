package command

import (
	"context"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
)

type CloneCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewCloneCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *CloneCommand {
	return &CloneCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

func (c *CloneCommand) RunClone(ctx context.Context, repository string, ssh bool, session SessionMode) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	repo, err := repositories.Parse(rootDir, repository, func() (string, error) { return c.config.User(ctx) })
	if err != nil {
		return err
	}

	branch, err := WithDirCleanup(repo.ProjectDir, func() (string, error) {
		return c.cloneRepo(ctx, repo, repo.RemoteURL(ssh))
	})
	if err != nil {
		return err
	}

	c.log.InfoContext(ctx, repo.WorktreeDir(branch))

	if err := OpenSession(ctx, c.tmux, repo, branch, session); err != nil {
		c.log.WarnContext(ctx, "failed to open the session", slog.Any("err", err))
	}

	return nil
}

func (c *CloneCommand) cloneRepo(ctx context.Context, repo *repositories.Repository, remoteURL string) (string, error) {
	bareDir := repo.BareDir()

	err := c.git.Clone(ctx, remoteURL, bareDir, git.CloneOpt{
		Bare: true,
	})
	if err != nil {
		return "", err
	}

	origin := git.RemoteOrigin

	// A bare clone has no refspec: set one to get remote-tracking branches.
	if err := c.git.SetLocalConfig(ctx, bareDir, git.ConfigKeyRemoteFetch(origin), git.ConfigValueFetchRefspec(origin)); err != nil {
		return "", err
	}
	if err := c.git.Fetch(ctx, bareDir, origin); err != nil {
		return "", err
	}

	// A bare clone copies every branch: keep only the default one.
	branch, err := c.git.HeadBranch(ctx, bareDir)
	if err != nil {
		return "", err
	}
	branches, err := c.git.LocalBranches(ctx, bareDir)
	if err != nil {
		return "", err
	}
	for _, other := range branches {
		if other != branch {
			if err := c.git.DeleteBranch(ctx, bareDir, other, git.DeleteBranchOpt{Force: true}); err != nil {
				return "", err
			}
		}
	}

	exists, err := c.git.BranchExists(ctx, bareDir, branch)
	if err != nil {
		return "", err
	}
	if exists {
		if err := c.git.SetUpstream(ctx, bareDir, branch, git.RemoteBranch(origin, branch)); err != nil {
			return "", err
		}
	}
	err = c.git.AddWorktree(ctx, bareDir, branch, repo.WorktreeDir(branch), git.AddWorktreeOpt{
		Orphan:     !exists,
		NoCheckout: false,
	})
	if err != nil {
		return "", err
	}

	return branch, nil
}
