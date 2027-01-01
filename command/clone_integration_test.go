package command_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunCloneIntegration(t *testing.T) {
	t.Run("clones the repository with a worktree of the default branch", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		e.createRemote(t, "main", "topic")
		cmd := command.NewCloneCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunClone(t.Context(), "user/project", false, command.SessionModeDetach)
		require.NoError(t, err)

		mainDir := e.worktreeDir("main")
		assert.Equal(t, "main", readFile(t, filepath.Join(mainDir, "README.md")))
		// Only the default branch is kept as a local branch, tracking origin.
		assert.Equal(t, []string{"main"}, branches(t, e.bareDir))
		assert.Equal(t, "origin/main", run(t, "git", "-C", mainDir, "rev-parse", "--abbrev-ref", "main@{upstream}"))
		assert.Subset(t, strings.Fields(run(t, "git", "--git-dir="+e.bareDir, "branch", "--remotes", "--format=%(refname:short)")), []string{"origin/main", "origin/topic"})
		assert.Equal(t, []string{"main"}, windows(t))
		assert.NotContains(t, e.log.String(), "level=WARN")
	})

	t.Run("clones the default branch that is not main", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.createRemote(t, "trunk")
		cmd := command.NewCloneCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunClone(t.Context(), "user/project", false, command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, "trunk", readFile(t, filepath.Join(e.worktreeDir("trunk"), "README.md")))
		assert.NoDirExists(t, e.worktreeDir("main"))
	})

	t.Run("clones an empty repository with an orphan worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.createRemote(t)
		cmd := command.NewCloneCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunClone(t.Context(), "user/project", false, command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, "main", run(t, "git", "-C", e.worktreeDir("main"), "branch", "--show-current"))
		assert.Empty(t, branches(t, e.bareDir))
	})

	t.Run("removes the project directory if cloning fails", func(t *testing.T) {
		e := newIntegrationEnv(t)
		cmd := command.NewCloneCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunClone(t.Context(), "user/missing", false, command.SessionModeNone)
		require.Error(t, err)

		assert.NoDirExists(t, filepath.Join(e.rootDir, "github.com"))
	})
}
