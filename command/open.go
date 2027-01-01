package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
)

type OpenCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewOpenCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *OpenCommand {
	return &OpenCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunOpen opens the repository in its tmux session with a window for each worktree.
func (c *OpenCommand) RunOpen(ctx context.Context, repository string, session SessionMode) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	repo, err := resolveRepository(rootDir, repository)
	if err != nil {
		return err
	}

	worktrees, err := listWorktrees(ctx, c.git, repo)
	if err != nil {
		return err
	}

	c.log.InfoContext(ctx, worktrees[0].dir)

	return c.openWindows(ctx, repo, worktrees, session)
}

// resolveRepository returns the local repository of the query: the one the URL names, or otherwise
// the one findRepository finds.
func resolveRepository(rootDir string, query string) (*repositories.Repository, error) {
	if !strings.Contains(query, ":") {
		repo, ok, err := findRepository(rootDir, strings.Trim(query, "/"))
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("repository not found: %s", query)
		}
		return repo, nil
	}

	repo, err := repositories.Parse(rootDir, query, func() (string, error) {
		return "", fmt.Errorf("invalid repository: %s", query)
	})
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(repo.BareDir()); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("repository not found: %s", query)
		}
		return nil, err
	}

	return repo, nil
}

// findRepository returns the local repository whose name `<host>/<user>/<project>` is name, or
// otherwise ends with `/<name>`, such as with name `<user>/<project>` or `<project>`. It fails if
// more than one ends with it.
func findRepository(rootDir string, name string) (*repositories.Repository, bool, error) {
	repos, err := repositories.List(rootDir)
	if err != nil {
		return nil, false, err
	}

	var matches []*repositories.Repository
	for _, repo := range repos {
		if repo.Name() == name {
			return repo, true, nil
		}
		if strings.HasSuffix(repo.Name(), "/"+name) {
			matches = append(matches, repo)
		}
	}

	switch len(matches) {
	case 0:
		return nil, false, nil
	case 1:
		return matches[0], true, nil
	default:
		names := make([]string, 0, len(matches))
		for _, repo := range matches {
			names = append(names, repo.Name())
		}
		return nil, false, fmt.Errorf("%s is ambiguous: %s", name, strings.Join(names, ", "))
	}
}

// openWindows opens a window for each worktree in the session of repo, and attaches to it.
func (c *OpenCommand) openWindows(ctx context.Context, repo *repositories.Repository, worktrees []worktree, sessionMode SessionMode) error {
	if sessionMode == SessionModeNone {
		return nil
	}

	session := c.tmux.SanitizeSessionName(repo.Name())

	if err := ensureWindows(ctx, c.tmux, session, worktrees); err != nil {
		return err
	}

	if sessionMode == SessionModeAttach {
		if err := c.tmux.AttachSession(ctx, session); err != nil {
			return err
		}
	}

	return nil
}
