package command

import (
	"context"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/tmux"
)

type OpenCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewOpenCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *OpenCommand {
	return &OpenCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunOpen opens the repository in its tmux session with a window for each worktree.
func (c *OpenCommand) RunOpen(_ context.Context, _ string, _ SessionMode) error {
	return nil
}
