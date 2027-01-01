package command_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

// newRemoveIntegrationEnv clones github.com/user/project, adds a worktree of feature/foo, and opens
// a tmux session with a window for the worktrees of main and feature/foo.
func newRemoveIntegrationEnv(t *testing.T) (*integrationEnv, *command.RemoveCommand) {
	t.Helper()

	e := newIntegrationEnv(t)
	e.setupTmux(t)
	e.cloneProject(t)
	featureDir := e.addWorktree(t, "feature/foo")

	run(t, "tmux", "new-session", "-d", "-s", integrationSession, "-n", "main", "-c", e.worktreeDir("main"))
	run(t, "tmux", "new-window", "-d", "-t", "="+integrationSession+":", "-n", "feature/foo", "-c", featureDir)

	return e, command.NewRemoveCommand(e.logger, e.config, e.git, e.tmux)
}

func TestRunRemoveIntegration(t *testing.T) {
	t.Run("removes the worktree of the current directory", func(t *testing.T) {
		e, cmd := newRemoveIntegrationEnv(t)
		featureDir := e.worktreeDir("feature/foo")
		require.NoError(t, os.MkdirAll(filepath.Join(featureDir, "sub"), 0o755))
		t.Chdir(filepath.Join(featureDir, "sub"))

		err := cmd.RunRemove(t.Context(), opt.None[string](), command.RemoveOpt{Force: true, DeleteBranch: true})
		require.NoError(t, err)

		assert.NoDirExists(t, filepath.Join(e.projectDir, "feature"))
		assert.DirExists(t, e.worktreeDir("main"))
		assert.Equal(t, []string{"main"}, branches(t, e.bareDir))
		assert.Equal(t, []string{"main"}, windows(t))
	})

	t.Run("removes the worktree of the given branch", func(t *testing.T) {
		e, cmd := newRemoveIntegrationEnv(t)
		t.Chdir(e.worktreeDir("main"))

		err := cmd.RunRemove(t.Context(), opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.NoError(t, err)

		assert.NoDirExists(t, filepath.Join(e.projectDir, "feature"))
		assert.Equal(t, []string{"feature/foo", "main"}, branches(t, e.bareDir))
		assert.Equal(t, []string{"main"}, windows(t))
	})

	t.Run("keeps a worktree with changes without force", func(t *testing.T) {
		e, cmd := newRemoveIntegrationEnv(t)
		featureDir := e.worktreeDir("feature/foo")
		writeFile(t, filepath.Join(featureDir, "new.txt"), "new")
		t.Chdir(e.worktreeDir("main"))

		err := cmd.RunRemove(t.Context(), opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.Error(t, err)

		assert.FileExists(t, filepath.Join(featureDir, "new.txt"))
		assert.Equal(t, []string{"main", "feature/foo"}, windows(t))
	})

	t.Run("fails outside worktrees", func(t *testing.T) {
		e, cmd := newRemoveIntegrationEnv(t)
		t.Chdir(e.projectDir)

		err := cmd.RunRemove(t.Context(), opt.None[string](), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorContains(t, err, "not in a worktree")

		assert.DirExists(t, e.worktreeDir("feature/foo"))
		assert.Equal(t, []string{"main", "feature/foo"}, windows(t))
	})
}
