package command

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
)

const (
	// listMarkSession marks a repository whose tmux session is open.
	listMarkSession string = "* "
	// listMarkNoSession pads a repository without a session, to align it with those with one.
	listMarkNoSession string = "  "
)

type ListCommand struct {
	log    *slog.Logger
	config config.Config
	tmux   tmux.Tmux
	out    io.Writer
}

func NewListCommand(
	log *slog.Logger,
	config config.Config,
	tmux tmux.Tmux,
	out io.Writer,
) *ListCommand {
	return &ListCommand{
		log:    log,
		config: config,
		tmux:   tmux,
		out:    out,
	}
}

// RunList prints the repositories as `<host>/<user>/<project>`, or their absolute paths with
// fullPath, one per line in the order of their names. Each line begins with a mark of whether the
// tmux session of the repository is open: "* " if it is, and "  " if not.
func (c *ListCommand) RunList(ctx context.Context, fullPath bool) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	repos, err := repositories.List(rootDir)
	if err != nil {
		return err
	}

	sessions := c.sessions(ctx)
	for _, repo := range repos {
		mark := listMarkNoSession
		if _, ok := sessions[c.tmux.SanitizeSessionName(repo.Name())]; ok {
			mark = listMarkSession
		}

		line := repo.Name()
		if fullPath {
			line = repo.ProjectDir
		}
		if _, err := fmt.Fprintln(c.out, mark+line); err != nil {
			return err
		}
	}

	return nil
}

// sessions returns the names of the tmux sessions. If they cannot be listed, such as when tmux is
// not installed, it warns and returns none, as the repositories can be listed without them.
func (c *ListCommand) sessions(ctx context.Context) map[tmux.SessionName]struct{} {
	names, err := c.tmux.Sessions(ctx)
	if err != nil {
		c.log.WarnContext(ctx, "failed to list the tmux sessions", slog.Any("err", err))
		return map[tmux.SessionName]struct{}{}
	}

	sessions := make(map[tmux.SessionName]struct{}, len(names))
	for _, name := range names {
		sessions[name] = struct{}{}
	}

	return sessions
}
