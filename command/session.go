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
