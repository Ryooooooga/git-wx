package command_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunAddIntegration(t *testing.T) {
	t.Run("adds a new branch from the HEAD of the current worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.cloneProject(t)
		baseDir := e.addWorktree(t, "base")
		run(t, "git", "-C", baseDir, "commit", "--quiet", "--allow-empty", "-m", "base")
		run(t, "tmux", "new-session", "-d", "-s", integrationSession, "-n", "main", "-c", e.worktreeDir("main"))
		t.Chdir(baseDir)
		cmd := command.NewAddCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunAdd(t.Context(), "feature/foo", command.SessionModeDetach)
		require.NoError(t, err)

		featureDir := e.worktreeDir("feature/foo")
		assert.Equal(t, "feature/foo", run(t, "git", "-C", featureDir, "branch", "--show-current"))
		assert.Equal(t, run(t, "git", "-C", baseDir, "rev-parse", "HEAD"), run(t, "git", "-C", featureDir, "rev-parse", "HEAD"))
		assert.Equal(t, []string{"main", "feature/foo"}, windows(t))
	})

	t.Run("adds a new branch from the default branch outside worktrees", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		t.Chdir(e.projectDir)
		cmd := command.NewAddCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunAdd(t.Context(), "feature", command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, run(t, "git", "--git-dir="+e.bareDir, "rev-parse", "origin/main"), run(t, "git", "-C", e.worktreeDir("feature"), "rev-parse", "HEAD"))
	})

	t.Run("adds a branch tracking the remote branch", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewAddCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunAdd(t.Context(), "topic", command.SessionModeNone)
		require.NoError(t, err)

		topicDir := e.worktreeDir("topic")
		assert.Equal(t, "topic", readFile(t, filepath.Join(topicDir, "README.md")))
		assert.Equal(t, "origin/topic", run(t, "git", "-C", topicDir, "rev-parse", "--abbrev-ref", "topic@{upstream}"))
	})

	t.Run("adds the local branch", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		run(t, "git", "--git-dir="+e.bareDir, "branch", "local", "main")
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewAddCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunAdd(t.Context(), "local", command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, "local", run(t, "git", "-C", e.worktreeDir("local"), "branch", "--show-current"))
	})

	t.Run("fails if the worktree exists", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneProject(t)
		t.Chdir(e.worktreeDir("main"))
		cmd := command.NewAddCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunAdd(t.Context(), "main", command.SessionModeNone)
		require.ErrorContains(t, err, "already exists")
	})
}
