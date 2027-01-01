//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package tmux

import (
	"context"
)

type Tmux interface {
	SanitizeSessionName(name string) SessionName
	HasSession(ctx context.Context, session SessionName) (bool, error)
	// NewSession creates a detached session whose first window is window in dir.
	NewSession(ctx context.Context, session SessionName, window string, dir string) error
	// AttachSession attaches to session from outside the multiplexer, or switches the client to
	// it from inside.
	AttachSession(ctx context.Context, session SessionName) error
}

type SessionName string
