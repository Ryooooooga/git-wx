package command_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunInitIntegration(t *testing.T) {
	t.Run("creates a bare repository and an orphan worktree", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		cmd := command.NewInitCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunInit(t.Context(), "project", false, command.SessionModeDetach)
		require.NoError(t, err)

		assert.Equal(t, "true", run(t, "git", "--git-dir="+e.bareDir, "config", "core.bare"))
		assert.Equal(t, "https://github.com/user/project", run(t, "git", "--git-dir="+e.bareDir, "config", "remote.origin.url"))
		assert.Equal(t, "+refs/heads/*:refs/remotes/origin/*", run(t, "git", "--git-dir="+e.bareDir, "config", "remote.origin.fetch"))
		assert.Equal(t, "main", run(t, "git", "-C", e.worktreeDir("main"), "branch", "--show-current"))
		assert.Equal(t, []string{"main"}, windows(t))
		assert.NotContains(t, e.log.String(), "level=WARN")
	})

	t.Run("uses the SSH URL", func(t *testing.T) {
		e := newIntegrationEnv(t)
		cmd := command.NewInitCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunInit(t.Context(), "github.com/user/project", true, command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, "ssh://git@github.com/user/project.git", run(t, "git", "--git-dir="+e.bareDir, "config", "remote.origin.url"))
	})

	t.Run("fails if the project directory exists", func(t *testing.T) {
		e := newIntegrationEnv(t)
		cmd := command.NewInitCommand(e.logger, e.config, e.git, e.tmux)
		writeFile(t, e.projectDir+"/file", "keep")

		err := cmd.RunInit(t.Context(), "project", false, command.SessionModeNone)
		require.ErrorContains(t, err, "already exists")

		assert.Equal(t, "keep", readFile(t, e.projectDir+"/file"))
	})
}
