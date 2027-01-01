package command

import (
	"context"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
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
	return nil
}
