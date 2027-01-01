package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunOpenIntegration(t *testing.T) {
	t.Run("opens a session with a window for each worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.cloneProject(t)
		e.addWorktree(t, "feature/foo")
		e.addWorktree(t, "bar")
		cmd := command.NewOpenCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunOpen(t.Context(), "project", command.SessionModeDetach)
		require.NoError(t, err)

		// The default branch comes first.
		assert.Equal(t, []string{"main", "bar", "feature/foo"}, windows(t))
	})

	t.Run("adds the missing windows to the session", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.cloneProject(t)
		e.addWorktree(t, "feature/foo")
		run(t, "tmux", "new-session", "-d", "-s", integrationSession, "-n", "main", "-c", e.worktreeDir("main"))
		cmd := command.NewOpenCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunOpen(t.Context(), "github.com/user/project", command.SessionModeDetach)
		require.NoError(t, err)

		assert.Equal(t, []string{"main", "feature/foo"}, windows(t))
	})

	t.Run("fails for a missing repository", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		cmd := command.NewOpenCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunOpen(t.Context(), "missing", command.SessionModeNone)
		require.ErrorContains(t, err, "repository not found")
	})
}
