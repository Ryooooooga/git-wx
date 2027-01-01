package command

import (
	"context"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

type InitCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewInitCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *InitCommand {
	return &InitCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

func (c *InitCommand) RunInit(ctx context.Context, repository string, ssh bool, session SessionMode) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	repo, err := repositories.Parse(rootDir, repository, func() (string, error) { return c.config.User(ctx) })
	if err != nil {
		return err
	}

	defaultBranch, err := c.config.DefaultBranch(ctx)
	if err != nil {
		return err
	}

	worktreeDir := repo.WorktreeDir(defaultBranch)

	_, err = WithDirCleanup(repo.ProjectDir, func() (struct{}, error) {
		return struct{}{}, c.initRepo(ctx, repo, defaultBranch, repo.WorktreeDir(defaultBranch), ssh)
	})
	if err != nil {
		return err
	}

	c.log.InfoContext(ctx, worktreeDir)

	if err := OpenSession(ctx, c.tmux, repo, defaultBranch, session); err != nil {
		c.log.WarnContext(ctx, "failed to open the session", slog.Any("err", err))
	}

	return nil
}

func (c *InitCommand) initRepo(ctx context.Context, repo *repositories.Repository, branch string, worktreeDir string, ssh bool) error {
	bareDir := repo.BareDir()

	err := c.git.Init(ctx, bareDir, git.InitOpt{
		DefaultBranch: opt.Some(branch),
		Bare:          true,
	})
	if err != nil {
		return err
	}
	if err := c.git.AddRemote(ctx, bareDir, git.RemoteOrigin, repo.RemoteURL(ssh)); err != nil {
		return err
	}
	if err := c.git.SetLocalConfig(ctx, bareDir, git.ConfigKeyRemoteFetch(git.RemoteOrigin), git.ConfigValueFetchRefspec(git.RemoteOrigin)); err != nil {
		return err
	}

	err = c.git.AddWorktree(ctx, bareDir, branch, repo.WorktreeDir(branch), git.AddWorktreeOpt{
		Orphan: true,
	})
	if err != nil {
		return err
	}

	return nil
}
