package command

import (
	"context"
)

type InitCommand struct {
}

func (c *InitCommand) RunInit(ctx context.Context, repository string, ssh bool, session string) error {
	panic("init")
}
