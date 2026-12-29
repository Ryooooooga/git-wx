package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Ryooooooga/git-wx/cli"
)

type dummyCommand struct {
}

func (c *dummyCommand) RunInit(ctx context.Context, repository string, ssh bool, session string) error {
	panic("init")
}

func (c *dummyCommand) RunClone(ctx context.Context, repository string, ssh bool, session string) error {
	panic("clone")
}

// version is set at build time with `-ldflags "-X main.version=..."`.
var version = "dev"

func main() {
	ctx := context.Background()

	var cmd dummyCommand
	if err := cli.Run(ctx, &cmd, os.Args, version); err != nil {
		fmt.Fprintf(os.Stderr, "git-wx: %v", err)
		os.Exit(1)
	}
}
