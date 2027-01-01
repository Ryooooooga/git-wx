package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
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

	worktrees, err := c.worktrees(ctx, repo)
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

// worktree is a worktree to open as a window.
type worktree struct {
	name string
	dir  string
}

// worktrees returns the worktrees of repo, each named after its branch as add names its window, or
// after its directory if its HEAD is detached. The worktree of the default branch comes first, and
// the rest are sorted by name.
func (c *OpenCommand) worktrees(ctx context.Context, repo *repositories.Repository) ([]worktree, error) {
	bareDir := repo.BareDir()

	wts, err := c.git.Worktrees(ctx, bareDir)
	if err != nil {
		return nil, err
	}
	if len(wts) == 0 {
		return nil, fmt.Errorf("no worktrees in %s", repo.ProjectDir)
	}

	head, err := c.git.HeadBranch(ctx, bareDir)
	if err != nil {
		return nil, err
	}

	worktrees := make([]worktree, 0, len(wts))
	for _, wt := range wts {
		worktrees = append(worktrees, worktree{name: worktreeName(repo, wt), dir: wt.Dir})
	}

	slices.SortStableFunc(worktrees, func(a, b worktree) int {
		switch {
		case a.name == b.name:
			return 0
		case a.name == head:
			return -1
		case b.name == head:
			return 1
		default:
			return strings.Compare(a.name, b.name)
		}
	})

	return worktrees, nil
}

func worktreeName(repo *repositories.Repository, wt git.Worktree) string {
	if wt.Branch != "" {
		return wt.Branch
	}

	if rel, err := filepath.Rel(repo.ProjectDir, wt.Dir); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return filepath.Base(wt.Dir)
}

// openWindows creates the session of repo with the first worktree as its first window if it does
// not exist, adds a window for each worktree that has none, and attaches to the session.
func (c *OpenCommand) openWindows(ctx context.Context, repo *repositories.Repository, worktrees []worktree, sessionMode SessionMode) error {
	if sessionMode == SessionModeNone {
		return nil
	}

	session := c.tmux.SanitizeSessionName(repo.Name())

	exists, err := c.tmux.HasSession(ctx, session)
	if err != nil {
		return err
	}

	var opened []string
	if exists {
		windows, err := c.tmux.Windows(ctx, session)
		if err != nil {
			return err
		}
		for _, window := range windows {
			opened = append(opened, window.Name)
		}
	} else {
		first := worktrees[0]
		if err := c.tmux.NewSession(ctx, session, first.name, first.dir); err != nil {
			return err
		}
		opened = append(opened, first.name)
	}

	for _, wt := range worktrees {
		if slices.Contains(opened, wt.name) {
			continue
		}
		if _, err := c.tmux.NewWindow(ctx, session, wt.name, wt.dir); err != nil {
			return err
		}
	}

	if sessionMode == SessionModeAttach {
		if err := c.tmux.AttachSession(ctx, session); err != nil {
			return err
		}
	}

	return nil
}
