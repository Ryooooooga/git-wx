package command

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
)

type SessionMode int

const (
	SessionModeAttach SessionMode = iota + 1
	SessionModeDetach
	SessionModeNone
)

var ErrInvalidSessionMode = errors.New("session mode must be one of attach,detach,none")

func ParseSessionMode(s string) (SessionMode, error) {
	switch s {
	case "attach":
		return SessionModeAttach, nil
	case "detach":
		return SessionModeDetach, nil
	case "none":
		return SessionModeNone, nil
	default:
		return 0, ErrInvalidSessionMode
	}
}

func OpenSession(ctx context.Context, tm tmux.Tmux, repo *repositories.Repository, branch string, sessionMode SessionMode) error {
	if sessionMode == SessionModeNone {
		return nil
	}

	session := tm.SanitizeSessionName(repo.Name())

	exists, err := tm.HasSession(ctx, session)
	if err != nil {
		return err
	}

	if !exists {
		if err := tm.NewSession(ctx, session, branch, repo.WorktreeDir(branch)); err != nil {
			return err
		}
	}

	if sessionMode == SessionModeAttach {
		if err := tm.AttachSession(ctx, session); err != nil {
			return err
		}
	}

	return nil
}

// OpenWindow opens a window for the worktree of branch in the session of repo: it creates the
// session with the window if the session does not exist, or adds the window to it otherwise.
func OpenWindow(ctx context.Context, tm tmux.Tmux, repo *repositories.Repository, branch string, sessionMode SessionMode) error {
	if sessionMode == SessionModeNone {
		return nil
	}

	session := tm.SanitizeSessionName(repo.Name())
	dir := repo.WorktreeDir(branch)

	exists, err := tm.HasSession(ctx, session)
	if err != nil {
		return err
	}

	if !exists {
		// The first window of a new session is its current window.
		if err := tm.NewSession(ctx, session, branch, dir); err != nil {
			return err
		}
	} else {
		window, err := tm.NewWindow(ctx, session, branch, dir)
		if err != nil {
			return err
		}

		if sessionMode == SessionModeAttach {
			if err := tm.SelectWindow(ctx, window); err != nil {
				return err
			}
		}
	}

	if sessionMode == SessionModeAttach {
		if err := tm.AttachSession(ctx, session); err != nil {
			return err
		}
	}

	return nil
}

// CloseWindows closes the windows for the worktree of branch in the session of repo, which are those
// named after branch as OpenWindow names them. It does nothing if the session does not exist.
func CloseWindows(ctx context.Context, tm tmux.Tmux, repo *repositories.Repository, branch string) error {
	session := tm.SanitizeSessionName(repo.Name())

	exists, err := tm.HasSession(ctx, session)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	windows, err := tm.Windows(ctx, session)
	if err != nil {
		return err
	}

	for _, window := range windows {
		if window.Name != branch {
			continue
		}
		if err := tm.KillWindow(ctx, window.ID); err != nil {
			return err
		}
	}

	return nil
}

// worktree is a worktree to open as a window.
type worktree struct {
	name string
	dir  string
}

// worktrees returns the worktrees of repo, each named after its branch as add names its window, or
// after its directory if its HEAD is detached. The worktree of the default branch comes first, and
// the rest are sorted by name.
func listWorktrees(ctx context.Context, g git.Git, repo *repositories.Repository) ([]worktree, error) {
	bareDir := repo.BareDir()

	wts, err := g.Worktrees(ctx, bareDir)
	if err != nil {
		return nil, err
	}
	if len(wts) == 0 {
		return nil, fmt.Errorf("no worktrees in %s", repo.ProjectDir)
	}

	head, err := g.HeadBranch(ctx, bareDir)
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

// ensureWindows creates session with the first worktree as its first window if it does not exist,
// and adds a window for each worktree that has none.
func ensureWindows(ctx context.Context, tm tmux.Tmux, session tmux.SessionName, worktrees []worktree) error {
	exists, err := tm.HasSession(ctx, session)
	if err != nil {
		return err
	}

	var opened []string
	if exists {
		windows, err := tm.Windows(ctx, session)
		if err != nil {
			return err
		}
		for _, window := range windows {
			opened = append(opened, window.Name)
		}
	} else {
		first := worktrees[0]
		if err := tm.NewSession(ctx, session, first.name, first.dir); err != nil {
			return err
		}
		opened = append(opened, first.name)
	}

	for _, wt := range worktrees {
		if slices.Contains(opened, wt.name) {
			continue
		}
		if _, err := tm.NewWindow(ctx, session, wt.name, wt.dir); err != nil {
			return err
		}
	}

	return nil
}
