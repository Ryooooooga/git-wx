package command

import (
	"context"
	"errors"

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
