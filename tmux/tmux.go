//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package tmux

import (
	"context"
)

type Tmux interface {
	SanitizeSessionName(name string) SessionName
	HasSession(ctx context.Context, session SessionName) (bool, error)
	// Sessions returns the names of the sessions, or none if no server is running.
	Sessions(ctx context.Context) ([]SessionName, error)
	// NewSession creates a detached session whose first window is window in dir.
	NewSession(ctx context.Context, session SessionName, window string, dir string) error
	// NewWindow creates window in dir in the background of session, and returns its ID.
	NewWindow(ctx context.Context, session SessionName, window string, dir string) (WindowID, error)
	// SelectWindow makes window the current window of its session.
	SelectWindow(ctx context.Context, window WindowID) error
	// Windows returns the windows of session.
	Windows(ctx context.Context, session SessionName) ([]Window, error)
	// KillWindow closes window.
	KillWindow(ctx context.Context, window WindowID) error
	// AttachSession attaches to session from outside the multiplexer, or switches the client to
	// it from inside.
	AttachSession(ctx context.Context, session SessionName) error
}

type SessionName string

// WindowID identifies a window uniquely across the server, such as @1.
type WindowID string

type Window struct {
	ID   WindowID
	Name string
}
