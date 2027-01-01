package command

import (
	"context"
	"io"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
)

type ListCommand struct {
	log    *slog.Logger
	config config.Config
	out    io.Writer
}

func NewListCommand(
	log *slog.Logger,
	config config.Config,
	out io.Writer,
) *ListCommand {
	return &ListCommand{
		log:    log,
		config: config,
		out:    out,
	}
}

// RunList prints the repositories.
func (c *ListCommand) RunList(_ context.Context, _ bool) error {
	return nil
}
