package command_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

// cloneNonBare clones github.com/user/project, whose remote has the branches main and topic, as a
// non-bare repository at dir with an scp-like URL of origin, with topic checked out, a staged change and an untracked file.
func (e *integrationEnv) cloneNonBare(t *testing.T, dir string) {
	t.Helper()

	e.createRemote(t, "main", "topic")
	run(t, "git", "clone", "--quiet", "https://github.com/user/project", dir)
	// git rewrites an https URL of GitHub to the remote on disk, even in git remote get-url.
	run(t, "git", "-C", dir, "remote", "set-url", "origin", "git@github.com:user/project.git")
	run(t, "git", "-C", dir, "switch", "--quiet", "topic")
	writeFile(t, filepath.Join(dir, "README.md"), "staged")
	run(t, "git", "-C", dir, "add", "README.md")
	writeFile(t, filepath.Join(dir, "untracked.txt"), "untracked")
}

func TestRunMigrateIntegration(t *testing.T) {
	t.Run("moves a repository to the root", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.setupTmux(t)
		srcDir := filepath.Join(e.home, "work", "project")
		e.cloneNonBare(t, srcDir)
		cmd := command.NewMigrateCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunMigrate(t.Context(), opt.Some(srcDir), command.SessionModeDetach)
		require.NoError(t, err)

		assert.NoDirExists(t, srcDir)
		assert.Equal(t, "true", run(t, "git", "--git-dir="+e.bareDir, "config", "core.bare"))
		topicDir := e.worktreeDir("topic")
		assert.Equal(t, "topic", run(t, "git", "-C", topicDir, "branch", "--show-current"))
		// The changes are kept, staged or not.
		assert.Equal(t, "M  README.md\n?? untracked.txt", run(t, "git", "-C", topicDir, "status", "--porcelain"))
		assert.Equal(t, "staged", readFile(t, filepath.Join(topicDir, "README.md")))
		assert.Equal(t, []string{"topic"}, windows(t))
		assert.NotContains(t, e.log.String(), "level=WARN")
	})

	t.Run("moves a repository already in its project directory", func(t *testing.T) {
		e := newIntegrationEnv(t)
		e.cloneNonBare(t, e.projectDir)
		cmd := command.NewMigrateCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunMigrate(t.Context(), opt.Some(e.projectDir), command.SessionModeNone)
		require.NoError(t, err)

		assert.Equal(t, "true", run(t, "git", "--git-dir="+e.bareDir, "config", "core.bare"))
		assert.Equal(t, "M  README.md\n?? untracked.txt", run(t, "git", "-C", e.worktreeDir("topic"), "status", "--porcelain"))
		assert.NoDirExists(t, e.projectDir+".wx-migrating")
	})

	t.Run("moves the repository of the current directory without dir", func(t *testing.T) {
		e := newIntegrationEnv(t)
		srcDir := filepath.Join(e.home, "work", "project")
		e.cloneNonBare(t, srcDir)
		writeFile(t, filepath.Join(srcDir, "sub", "file.txt"), "sub")
		t.Chdir(filepath.Join(srcDir, "sub"))
		cmd := command.NewMigrateCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunMigrate(t.Context(), opt.None[string](), command.SessionModeNone)
		require.NoError(t, err)

		assert.NoDirExists(t, srcDir)
		assert.Equal(t, "sub", readFile(t, filepath.Join(e.worktreeDir("topic"), "sub", "file.txt")))
	})

	t.Run("keeps a repository with linked worktrees", func(t *testing.T) {
		e := newIntegrationEnv(t)
		srcDir := filepath.Join(e.home, "work", "project")
		e.cloneNonBare(t, srcDir)
		run(t, "git", "-C", srcDir, "worktree", "add", "--quiet", filepath.Join(e.home, "work", "linked"), "main")
		cmd := command.NewMigrateCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunMigrate(t.Context(), opt.Some(srcDir), command.SessionModeNone)
		require.ErrorContains(t, err, "linked worktrees")

		assert.DirExists(t, filepath.Join(srcDir, ".git"))
		assert.NoDirExists(t, e.projectDir)
	})

	t.Run("moves everything back if the project directory cannot be created", func(t *testing.T) {
		e := newIntegrationEnv(t)
		srcDir := filepath.Join(e.home, "work", "project")
		e.cloneNonBare(t, srcDir)
		// A file where the directory of the user should be.
		writeFile(t, filepath.Join(e.rootDir, "github.com", "user"), "")
		cmd := command.NewMigrateCommand(e.logger, e.config, e.git, e.tmux)

		err := cmd.RunMigrate(t.Context(), opt.Some(srcDir), command.SessionModeNone)
		require.Error(t, err)

		assert.Equal(t, "M  README.md\n?? untracked.txt", run(t, "git", "-C", srcDir, "status", "--porcelain"))
	})
}
