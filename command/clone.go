package command

import (
	"context"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/repositories"
)

type CloneCommand struct {
	config config.Config
}

func NewCloneCommand(config config.Config) *CloneCommand {
	return &CloneCommand{
		config: config,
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

	_, _, _ = repo, ssh, session
	panic("clone")
}
