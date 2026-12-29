package main

import (
	"context"
	"fmt"
	"os"

	"github.com/Ryooooooga/git-wx/cli"
	"github.com/Ryooooooga/git-wx/command"
)

var _ cli.CommandRunner = (*commands)(nil)

type commands struct {
	command.InitCommand
	command.CloneCommand
}

// version is set at build time with `-ldflags "-X main.version=..."`.
var version = "dev"

func main() {
	ctx := context.Background()

	cmd := commands{
		InitCommand:  command.InitCommand{},
		CloneCommand: command.CloneCommand{},
	}
	if err := cli.Run(ctx, &cmd, os.Args, version); err != nil {
		fmt.Fprintf(os.Stderr, "git-wx: %v", err)
		os.Exit(1)
	}
}
