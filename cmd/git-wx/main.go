package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/Ryooooooga/git-wx/cli"
	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git/gitcli"
	"github.com/Ryooooooga/git-wx/github/ghcli"
	"github.com/Ryooooooga/git-wx/tmux/tmuxcli"
)

var _ cli.CommandRunner = (*commands)(nil)

type commands struct {
	*command.InitCommand
	*command.CloneCommand
	*command.OpenCommand
	*command.AddCommand
	*command.RemoveCommand
	*command.SwitchCommand
	*command.MigrateCommand
	*command.ListCommand
}

// version is set at build time with `-ldflags "-X main.version=..."`.
var version = "dev"

func main() {
	ctx := context.Background()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	git := gitcli.New()
	github := ghcli.New()
	tmux := tmuxcli.New()
	cfg := config.NewConfig(git, github)

	cmd := commands{
		InitCommand:    command.NewInitCommand(logger, cfg, git, tmux),
		CloneCommand:   command.NewCloneCommand(logger, cfg, git, tmux),
		OpenCommand:    command.NewOpenCommand(logger, cfg, git, tmux),
		AddCommand:     command.NewAddCommand(logger, cfg, git, tmux),
		RemoveCommand:  command.NewRemoveCommand(logger, cfg, git, tmux),
		SwitchCommand:  command.NewSwitchCommand(logger, cfg, git, tmux),
		MigrateCommand: command.NewMigrateCommand(logger, cfg, git, tmux),
		ListCommand:    command.NewListCommand(logger, cfg, tmux, os.Stdout),
	}
	completer := command.NewCompleter(cfg, git)
	if err := cli.Run(ctx, &cmd, completer, os.Args, version); err != nil {
		fmt.Fprintf(os.Stderr, "git-wx: %v\n", err)
		os.Exit(1)
	}
}
