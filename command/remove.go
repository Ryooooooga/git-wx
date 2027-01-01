package command

import (
	"context"
	"log/slog"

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

func (c *RemoveCommand) RunRemove(_ context.Context, _ string, _ bool) error {
	return nil
}
