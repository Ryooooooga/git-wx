package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunSwitchIntegration(t *testing.T) {
	t.Run("selects the window of the worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.cloneProject(t)
		e.addWorktree(t, "feature/foo")
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewSwitchCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunSwitch(t.Context(), "feature/foo", false, command.SessionModeDetach)
		require.NoError(t, err)

		assert.Equal(t, []string{"main", "feature/foo"}, windows(t))
		assert.Equal(t, "feature/foo", activeWindow(t))
	})

	t.Run("adds the worktree first with create", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.cloneProject(t)
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewSwitchCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunSwitch(t.Context(), "topic", true, command.SessionModeDetach)
		require.NoError(t, err)

		assert.Equal(t, "origin/topic", run(t, "git", "-C", e.worktreeDir("topic"), "rev-parse", "--abbrev-ref", "topic@{upstream}"))
		assert.Equal(t, []string{"main", "topic"}, windows(t))
		assert.Equal(t, "topic", activeWindow(t))
	})

	t.Run("fails for a missing worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewSwitchCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunSwitch(t.Context(), "missing", false, command.SessionModeDetach)
		require.ErrorContains(t, err, "no worktree")
	})
}
