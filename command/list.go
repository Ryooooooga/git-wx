package command

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/repositories"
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

// RunList prints the repositories as `<host>/<user>/<project>`, or their absolute paths with
// fullPath, one per line in the order of their names.
func (c *ListCommand) RunList(ctx context.Context, fullPath bool) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	repos, err := repositories.List(rootDir)
	if err != nil {
		return err
	}

	for _, repo := range repos {
		line := repo.Name()
		if fullPath {
			line = repo.ProjectDir
		}
		if _, err := fmt.Fprintln(c.out, line); err != nil {
			return err
		}
	}

	return nil
}
