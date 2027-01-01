package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/tmux"
)

type SwitchCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
	add    *AddCommand
}

func NewSwitchCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *SwitchCommand {
	return &SwitchCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
		add:    NewAddCommand(log, config, git, tmux),
	}
}

// RunSwitch selects the window of the worktree of branch in the session of the repository of the
// current directory, and attaches to the session. It opens the session and the missing windows as
// open does. With create, it adds the worktree first as add does.
func (c *SwitchCommand) RunSwitch(ctx context.Context, branch string, create bool, session SessionMode) error {
	repo, cwd, err := currentRepository(ctx, c.config)
	if err != nil {
		return err
	}

	worktreeDir := repo.WorktreeDir(branch)
	if create {
		if _, err := c.add.createWorktree(ctx, repo, branch, cwd); err != nil {
			return err
		}
	} else if _, err := os.Stat(worktreeDir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("no worktree at %s", worktreeDir)
		}
		return err
	}

	c.log.InfoContext(ctx, worktreeDir)

	if session == SessionModeNone {
		return nil
	}

	worktrees, err := listWorktrees(ctx, c.git, repo)
	if err != nil {
		return err
	}

	// The window is named after the branch checked out in the worktree, which may not be the one
	// its directory is named after.
	target, ok := findWorktree(worktrees, worktreeDir)
	if !ok {
		return fmt.Errorf("%s is not a worktree of %s", worktreeDir, repo.Name())
	}

	name := c.tmux.SanitizeSessionName(repo.Name())
	if err := ensureWindows(ctx, c.tmux, name, worktrees); err != nil {
		return err
	}

	window, err := findWindow(ctx, c.tmux, name, target.name)
	if err != nil {
		return err
	}
	if err := c.tmux.SelectWindow(ctx, window); err != nil {
		return err
	}

	if session == SessionModeAttach {
		if err := c.tmux.AttachSession(ctx, name); err != nil {
			return err
		}
	}

	return nil
}

// findWorktree returns the worktree at dir, comparing the paths with symlinks resolved as git may
// not have resolved them.
func findWorktree(worktrees []worktree, dir string) (worktree, bool) {
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return worktree{name: "", dir: ""}, false
	}

	for _, wt := range worktrees {
		if got, err := filepath.EvalSymlinks(wt.dir); err == nil && got == want {
			return wt, true
		}
	}

	return worktree{name: "", dir: ""}, false
}

// findWindow returns the first window of session named name.
func findWindow(ctx context.Context, tm tmux.Tmux, session tmux.SessionName, name string) (tmux.WindowID, error) {
	windows, err := tm.Windows(ctx, session)
	if err != nil {
		return "", err
	}

	for _, window := range windows {
		if window.Name == name {
			return window.ID, nil
		}
	}

	return "", fmt.Errorf("no window %s in the session %s", name, session)
}
