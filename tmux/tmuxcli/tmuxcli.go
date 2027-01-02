// Package tmuxcli implements tmux.Tmux with the tmux command.
package tmuxcli

import (
	"context"
	"os"
	"strings"

	"github.com/Ryooooooga/git-wx/tmux"
	"github.com/Ryooooooga/git-wx/utils/execx"
)

const tmuxCommand string = "tmux"

var _ tmux.Tmux = (*Tmux)(nil)

// tmux does not allow '.' and ':' in session names, as they separate the window and pane in a
// target.
var sessionNameReplacer = strings.NewReplacer(".", "_", ":", "_")

type Tmux struct{}

func New() *Tmux {
	return &Tmux{}
}

func (t *Tmux) output(ctx context.Context, args ...string) (string, error) {
	return execx.Output(ctx, tmuxCommand, args...)
}

func (t *Tmux) run(ctx context.Context, args ...string) error {
	return execx.Run(ctx, tmuxCommand, args...)
}

func (t *Tmux) SanitizeSessionName(name string) tmux.SessionName {
	return tmux.SessionName(sessionNameReplacer.Replace(name))
}

func (t *Tmux) HasSession(ctx context.Context, session tmux.SessionName) (bool, error) {
	_, err := t.output(ctx, "has-session", "-t", exactTarget(session))
	if err != nil {
		// tmux exits with 1 both when the session does not exist and when no server is running.
		if _, ok := execx.ExitCode(err); ok {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

func (t *Tmux) Sessions(ctx context.Context) ([]tmux.SessionName, error) {
	out, err := t.output(ctx, "list-sessions", "-F", "#{session_name}")
	if err != nil {
		// tmux exits with 1 when no server is running.
		if code, ok := execx.ExitCode(err); ok && code == 1 {
			return []tmux.SessionName{}, nil
		}
		return nil, err
	}

	sessions := []tmux.SessionName{}
	for line := range strings.Lines(out) {
		if name := strings.TrimSuffix(line, "\n"); name != "" {
			sessions = append(sessions, tmux.SessionName(name))
		}
	}

	return sessions, nil
}

func (t *Tmux) NewSession(ctx context.Context, session tmux.SessionName, window string, dir string) error {
	_, err := t.output(ctx, "new-session", "-d", "-s", string(session), "-n", window, "-c", dir)
	return err
}

func (t *Tmux) NewWindow(ctx context.Context, session tmux.SessionName, window string, dir string) (tmux.WindowID, error) {
	// The trailing colon makes the target a session, so that the window gets the next free index.
	out, err := t.output(ctx, "new-window", "-d", "-P", "-F", "#{window_id}", "-t", exactTarget(session)+":", "-n", window, "-c", dir)
	if err != nil {
		return "", err
	}

	return tmux.WindowID(strings.TrimSpace(out)), nil
}

func (t *Tmux) SelectWindow(ctx context.Context, window tmux.WindowID) error {
	_, err := t.output(ctx, "select-window", "-t", string(window))
	return err
}

func (t *Tmux) Windows(ctx context.Context, session tmux.SessionName) ([]tmux.Window, error) {
	// A window ID has no tab, so the name is everything after the first one.
	out, err := t.output(ctx, "list-windows", "-t", exactTarget(session)+":", "-F", "#{window_id}\t#{window_name}")
	if err != nil {
		return nil, err
	}

	windows := []tmux.Window{}
	for line := range strings.Lines(out) {
		id, name, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !ok {
			continue
		}
		windows = append(windows, tmux.Window{ID: tmux.WindowID(id), Name: name})
	}

	return windows, nil
}

func (t *Tmux) KillWindow(ctx context.Context, window tmux.WindowID) error {
	_, err := t.output(ctx, "kill-window", "-t", string(window))
	return err
}

func (t *Tmux) AttachSession(ctx context.Context, session tmux.SessionName) error {
	if insideTmux() {
		_, err := t.output(ctx, "switch-client", "-t", exactTarget(session))
		return err
	}

	// attach-session takes over the terminal.
	return t.run(ctx, "attach-session", "-t", exactTarget(session))
}

// exactTarget makes tmux match session by its exact name instead of by prefix or pattern.
func exactTarget(session tmux.SessionName) string {
	return "=" + string(session)
}

func insideTmux() bool {
	return os.Getenv("TMUX") != ""
}
