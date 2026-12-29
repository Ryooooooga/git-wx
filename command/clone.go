package command

import (
	"context"
)

type CloneCommand struct {
}

func (c *CloneCommand) RunClone(ctx context.Context, repository string, ssh bool, session string) error {
	panic("clone")
}
