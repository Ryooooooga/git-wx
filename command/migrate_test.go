package command_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/command"
	mockconfig "github.com/Ryooooooga/git-wx/config/mock"
	"github.com/Ryooooooga/git-wx/git"
	mockgit "github.com/Ryooooooga/git-wx/git/mock"
	"github.com/Ryooooooga/git-wx/tmux"
	mocktmux "github.com/Ryooooooga/git-wx/tmux/mock"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

type migrateTest struct {
	cmd     *command.MigrateCommand
	config  *mockconfig.MockConfig
	git     *mockgit.MockGit
	tmux    *mocktmux.MockTmux
	log     *bytes.Buffer
	rootDir string
	tmpDir  string
}

func newMigrateTest(t *testing.T) *migrateTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	// The command resolves the symlinks of the repository, such as /var of the temporary
	// directories of macOS.
	tmpDir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	return &migrateTest{
		cmd:     command.NewMigrateCommand(logger, cfg, g, tm),
		config:  cfg,
		git:     g,
		tmux:    tm,
		log:     &log,
		rootDir: filepath.Join(tmpDir, "root"),
		tmpDir:  tmpDir,
	}
}

// writeFiles writes files, keyed by their paths relative to dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
}

// assertFiles asserts that dir has files, keyed by their paths relative to dir.
func assertFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, content := range files {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if assert.NoError(t, err, name) {
			assert.Equal(t, content, string(got), name)
		}
	}
}

// repoFiles are the files of the repository made by makeRepo.
var repoFiles = map[string]string{
	".git/HEAD":      "ref: refs/heads/main\n",
	".git/config":    "[core]\n",
	".git/index":     "index",
	"README.md":      "readme",
	"src/main.go":    "package main",
	".gitignore":     "*.o",
	"untracked.o":    "object",
	"nested/.hidden": "hidden",
}

// worktreeFiles are repoFiles without the git directory.
var worktreeFiles = map[string]string{
	"README.md":      "readme",
	"src/main.go":    "package main",
	".gitignore":     "*.o",
	"untracked.o":    "object",
	"nested/.hidden": "hidden",
}

func makeRepo(t *testing.T, dir string) {
	t.Helper()

	writeFiles(t, dir, repoFiles)
}

// expectInspect expects the command to read the origin URL and the branch of the repository.
func (mt *migrateTest) expectInspect(ctx context.Context, gitDir string, url string, branch string, exists bool) {
	gomock.InOrder(
		mt.git.EXPECT().RemoteURL(ctx, gitDir, "origin").Return(url, nil),
		mt.git.EXPECT().HeadBranch(ctx, gitDir).Return(branch, nil),
		mt.git.EXPECT().BranchExists(ctx, gitDir, branch).Return(exists, nil),
	)
}

// addWorktree returns what git worktree add does to the file system: it creates the worktree with
// its .git file, and the git directory of the worktree.
func addWorktree(bareDir string, worktreeDir string) func(context.Context, string, string, string, git.AddWorktreeOpt) error {
	return func(context.Context, string, string, string, git.AddWorktreeOpt) error {
		if err := os.MkdirAll(worktreeDir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(worktreeDir, ".git"), []byte("gitdir: x\n"), 0o600); err != nil {
			return err
		}
		return os.MkdirAll(filepath.Join(bareDir, "worktrees", filepath.Base(worktreeDir)), 0o755)
	}
}

func TestRunMigrate(t *testing.T) {
	t.Parallel()

	t.Run("moves the repository and attaches to a new session", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "ghq", "github.com", "user", "project")
		makeRepo(t, srcDir)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "feature", "foo")
		worktreeGitDir := filepath.Join(bareDir, "worktrees", "foo")
		session := tmux.SessionName("github_com/user/project")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "git@github.com:user/project.git", "feature/foo", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "feature/foo", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: true}).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
			mt.git.EXPECT().GitDir(ctx, worktreeDir).Return(worktreeGitDir, nil),
		)
		gomock.InOrder(
			mt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session),
			mt.tmux.EXPECT().HasSession(ctx, session).Return(false, nil),
			mt.tmux.EXPECT().NewSession(ctx, session, "feature/foo", worktreeDir).Return(nil),
			mt.tmux.EXPECT().AttachSession(ctx, session).Return(nil),
		)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeAttach)
		require.NoError(t, err)

		assertFiles(t, bareDir, map[string]string{"HEAD": "ref: refs/heads/main\n", "config": "[core]\n"})
		assert.NoFileExists(t, filepath.Join(bareDir, "index"))
		assertFiles(t, worktreeDir, worktreeFiles)
		assertFiles(t, worktreeDir, map[string]string{".git": "gitdir: x\n"})
		assertFiles(t, worktreeGitDir, map[string]string{"index": "index"})
		assert.NoDirExists(t, srcDir)
		assert.DirExists(t, filepath.Dir(srcDir), "the parents of the repository are kept")
		assert.Contains(t, mt.log.String(), worktreeDir)
	})

	t.Run("adds an orphan worktree for an unborn branch", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		writeFiles(t, srcDir, map[string]string{".git/HEAD": "ref: refs/heads/main\n", "new.txt": "new"})
		projectDir := filepath.Join(mt.rootDir, "example.com", "user", "project")
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "main")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://example.com/user/project", "main", false)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "main", worktreeDir, git.AddWorktreeOpt{Orphan: true, NoCheckout: false}).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
		)

		// Without an index, there is nothing to move into the git directory of the worktree.
		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.NoError(t, err)
		assertFiles(t, worktreeDir, map[string]string{"new.txt": "new"})
		assert.NoDirExists(t, srcDir)
	})

	t.Run("migrates the repository in its project directory in place", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		makeRepo(t, projectDir)
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "main")
		worktreeGitDir := filepath.Join(bareDir, "worktrees", "main")
		tmpDir := projectDir + ".wx-migrating"

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(projectDir, ".git"), "https://github.com/user/project", "main", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "main", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: true}).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
			mt.git.EXPECT().GitDir(ctx, worktreeDir).Return(worktreeGitDir, nil),
		)

		// The path is through a symlink.
		link := filepath.Join(mt.tmpDir, "link")
		require.NoError(t, os.Symlink(projectDir, link))

		err := mt.cmd.RunMigrate(ctx, opt.Some(link), command.SessionModeNone)
		require.NoError(t, err)

		entries, err := os.ReadDir(projectDir)
		require.NoError(t, err)
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		assert.ElementsMatch(t, []string{".bare", "main"}, names)
		assertFiles(t, worktreeDir, worktreeFiles)
		assertFiles(t, worktreeGitDir, map[string]string{"index": "index"})
		assert.NoDirExists(t, tmpDir)
	})

	t.Run("migrates the repository of the current directory without dir", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "main")
		worktreeGitDir := filepath.Join(bareDir, "worktrees", "main")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.git.EXPECT().TopLevel(ctx, ".").Return(srcDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://github.com/user/project", "main", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "main", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: true}).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
			mt.git.EXPECT().GitDir(ctx, worktreeDir).Return(worktreeGitDir, nil),
		)

		err := mt.cmd.RunMigrate(ctx, opt.None[string](), command.SessionModeNone)
		require.NoError(t, err)

		assertFiles(t, worktreeDir, worktreeFiles)
		assert.NoDirExists(t, srcDir)
	})

	t.Run("fails without dir outside a non-bare repository", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.git.EXPECT().TopLevel(ctx, ".").Return("", assert.AnError)

		err := mt.cmd.RunMigrate(ctx, opt.None[string](), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		require.ErrorContains(t, err, "not in a non-bare repository")
	})

	t.Run("fails if the project directory exists", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		require.NoError(t, os.MkdirAll(projectDir, 0o755))

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://github.com/user/project", "main", true)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorContains(t, err, "already exists")
		assertFiles(t, srcDir, repoFiles)
	})

	t.Run("fails on a detached HEAD", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		gitDir := filepath.Join(srcDir, ".git")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.git.EXPECT().RemoteURL(ctx, gitDir, "origin").Return("https://github.com/user/project", nil)
		mt.git.EXPECT().HeadBranch(ctx, gitDir).Return("", assert.AnError)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		require.ErrorContains(t, err, "must be on a branch")
		assertFiles(t, srcDir, repoFiles)
		assert.NoDirExists(t, mt.rootDir)
	})

	t.Run("fails without origin", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.git.EXPECT().RemoteURL(ctx, filepath.Join(srcDir, ".git"), "origin").Return("", assert.AnError)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		assertFiles(t, srcDir, repoFiles)
	})

	rejected := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "a directory without .git",
			files: map[string]string{"README.md": "readme"},
			want:  "is not the top directory of a non-bare repository",
		},
		{
			name:  "a linked worktree or a submodule, whose .git is a file",
			files: map[string]string{".git": "gitdir: ../x\n"},
			want:  "is not the top directory of a non-bare repository",
		},
		{
			name:  "a repository with linked worktrees",
			files: map[string]string{".git/HEAD": "", ".git/worktrees/foo/HEAD": ""},
			want:  "has linked worktrees",
		},
		{
			name:  "a repository with submodules",
			files: map[string]string{".git/HEAD": "", ".git/modules/foo/HEAD": ""},
			want:  "has submodules",
		},
	}
	for _, tt := range rejected {
		t.Run("rejects "+tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			mt := newMigrateTest(t)
			srcDir := filepath.Join(mt.tmpDir, "project")
			writeFiles(t, srcDir, tt.files)

			mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)

			err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
			require.ErrorContains(t, err, tt.want)
			assertFiles(t, srcDir, tt.files)
		})
	}
}

func TestRunMigrateUndo(t *testing.T) {
	t.Parallel()

	t.Run("puts the repository back if the worktree cannot be added", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		bareDir := filepath.Join(mt.rootDir, "github.com", "user", "project", ".bare")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://github.com/user/project", "main", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().AddWorktree(ctx, bareDir, "main", gomock.Any(), gomock.Any()).Return(assert.AnError),
			mt.git.EXPECT().SetLocalConfig(gomock.Any(), bareDir, git.ConfigKey("core.bare"), "false").Return(nil),
		)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		assertFiles(t, srcDir, repoFiles)
		assert.NoDirExists(t, mt.rootDir, "the directories created are removed")
	})

	t.Run("puts the files back after moving them", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		require.NoError(t, os.MkdirAll(mt.rootDir, 0o755))
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "feature", "foo")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://github.com/user/project", "feature/foo", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "feature/foo", worktreeDir, gomock.Any()).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
			mt.git.EXPECT().GitDir(ctx, worktreeDir).Return("", assert.AnError),
			mt.git.EXPECT().SetLocalConfig(gomock.Any(), bareDir, git.ConfigKey("core.bare"), "false").Return(nil),
		)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		assertFiles(t, srcDir, repoFiles)
		assert.NoFileExists(t, filepath.Join(srcDir, ".git", "worktrees"))
		assert.NoDirExists(t, filepath.Join(mt.rootDir, "github.com"))
		assert.DirExists(t, mt.rootDir, "the root that existed is kept")
	})

	t.Run("puts the repository back in its project directory", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		makeRepo(t, projectDir)
		bareDir := filepath.Join(projectDir, ".bare")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(projectDir, ".git"), "https://github.com/user/project", "main", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(assert.AnError),
		)

		err := mt.cmd.RunMigrate(ctx, opt.Some(projectDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		assertFiles(t, projectDir, repoFiles)
		assert.NoDirExists(t, projectDir+".wx-migrating")
	})

	t.Run("keeps the files if it cannot move them back", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		mt := newMigrateTest(t)
		srcDir := filepath.Join(mt.tmpDir, "project")
		makeRepo(t, srcDir)
		projectDir := filepath.Join(mt.rootDir, "github.com", "user", "project")
		bareDir := filepath.Join(projectDir, ".bare")
		worktreeDir := filepath.Join(projectDir, "main")

		mt.config.EXPECT().RootDir(ctx).Return(mt.rootDir, nil)
		mt.expectInspect(ctx, filepath.Join(srcDir, ".git"), "https://github.com/user/project", "main", true)
		gomock.InOrder(
			mt.git.EXPECT().SetLocalConfig(ctx, bareDir, git.ConfigKey("core.bare"), "true").Return(nil),
			mt.git.EXPECT().
				AddWorktree(ctx, bareDir, "main", worktreeDir, gomock.Any()).
				DoAndReturn(addWorktree(bareDir, worktreeDir)),
			mt.git.EXPECT().
				GitDir(ctx, worktreeDir).
				DoAndReturn(func(context.Context, string) (string, error) {
					// Something takes the place of a file moved.
					if err := os.WriteFile(filepath.Join(srcDir, "README.md"), []byte("other"), 0o600); err != nil {
						return "", err
					}
					return "", assert.AnError
				}),
		)

		err := mt.cmd.RunMigrate(ctx, opt.Some(srcDir), command.SessionModeNone)
		require.ErrorIs(t, err, assert.AnError)
		require.ErrorContains(t, err, "failed to undo the migration")
		assertFiles(t, worktreeDir, map[string]string{"README.md": "readme"})
	})
}
