package command

import (
	"context"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/tmux"
)

type SwitchCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewSwitchCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *SwitchCommand {
	return &SwitchCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunSwitch switches to the window of the worktree of branch.
func (c *SwitchCommand) RunSwitch(_ context.Context, _ string, _ bool, _ SessionMode) error {
	return nil
}
