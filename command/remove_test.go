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

// removeTest sets up a project directory with worktrees of main and feature/foo, and changes the
// current directory to the worktree of main. As RunRemove reads the current directory, tests that
// use it cannot run in parallel.
type removeTest struct {
	cmd        *command.RemoveCommand
	config     *mockconfig.MockConfig
	git        *mockgit.MockGit
	tmux       *mocktmux.MockTmux
	log        *bytes.Buffer
	rootDir    string
	projectDir string
	bareDir    string
}

func newRemoveTest(t *testing.T) *removeTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	rootDir := t.TempDir()
	resolvedRootDir, err := filepath.EvalSymlinks(rootDir)
	require.NoError(t, err)

	projectDir := filepath.Join(resolvedRootDir, "github.com", "user", "project")
	bareDir := filepath.Join(projectDir, "project.git")
	require.NoError(t, os.MkdirAll(bareDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(projectDir, "main"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(projectDir, "feature", "foo"), 0o755))

	t.Chdir(filepath.Join(rootDir, "github.com", "user", "project", "main"))

	return &removeTest{
		cmd:        command.NewRemoveCommand(logger, cfg, g, tm),
		config:     cfg,
		git:        g,
		tmux:       tm,
		log:        &log,
		rootDir:    rootDir,
		projectDir: projectDir,
		bareDir:    bareDir,
	}
}

const removeTestSession tmux.SessionName = "github_com/user/project"

// expectNoSession expects closing the windows to find no session.
func (rt *removeTest) expectNoSession(ctx context.Context) {
	gomock.InOrder(
		rt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(removeTestSession),
		rt.tmux.EXPECT().HasSession(ctx, removeTestSession).Return(false, nil),
	)
}

// removeDir stands in for git removing the worktree directory.
func removeDir(dir string) func(any, any, any, any) error {
	return func(any, any, any, any) error {
		return os.RemoveAll(dir)
	}
}

func TestRunRemove(t *testing.T) {
	t.Run("removes the worktree and its empty parents", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().
			RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
			DoAndReturn(removeDir(worktreeDir))

		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(rt.projectDir, "feature"))
		assert.DirExists(t, rt.projectDir)
		assert.Contains(t, rt.log.String(), worktreeDir)
	})

	t.Run("keeps a parent that is not empty", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")
		require.NoError(t, os.MkdirAll(filepath.Join(rt.projectDir, "feature", "bar"), 0o755))

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().
			RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
			DoAndReturn(removeDir(worktreeDir))

		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(rt.projectDir, "feature", "bar"))
	})

	t.Run("passes force", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "main")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().
			RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: true}).
			DoAndReturn(removeDir(worktreeDir))

		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("main"), command.RemoveOpt{Force: true, DeleteBranch: false})
		require.NoError(t, err)
		assert.DirExists(t, rt.projectDir)
	})

	t.Run("leaves the worktree of the current directory before removing it", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")
		require.NoError(t, os.MkdirAll(filepath.Join(worktreeDir, "sub"), 0o755))
		t.Chdir(filepath.Join(worktreeDir, "sub"))

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
				DoAndReturn(func(any, any, any, any) error {
					// git fails in a current directory that is gone.
					cwd, err := os.Getwd()
					require.NoError(t, err)
					assert.Equal(t, rt.projectDir, cwd)
					return os.RemoveAll(worktreeDir)
				}),
			rt.git.EXPECT().DeleteBranch(ctx, rt.bareDir, "feature/foo", git.DeleteBranchOpt{Force: false}).Return(nil),
		)
		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: true})
		require.NoError(t, err)
	})

	t.Run("closes the windows of the worktree", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
				DoAndReturn(removeDir(worktreeDir)),
			rt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(removeTestSession),
			rt.tmux.EXPECT().HasSession(ctx, removeTestSession).Return(true, nil),
			rt.tmux.EXPECT().Windows(ctx, removeTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@2", Name: "feature/foo"},
			}, nil),
			rt.tmux.EXPECT().KillWindow(ctx, tmux.WindowID("@2")).Return(nil),
		)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.NoError(t, err)
	})

	t.Run("succeeds with a warning when the windows cannot be closed", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().RemoveWorktree(ctx, rt.bareDir, worktreeDir, gomock.Any()).DoAndReturn(removeDir(worktreeDir))
		rt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(removeTestSession)
		rt.tmux.EXPECT().HasSession(ctx, removeTestSession).Return(false, assert.AnError)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.NoError(t, err)
		assert.Contains(t, rt.log.String(), "level=WARN")
		assert.Contains(t, rt.log.String(), "failed to close the windows")
	})

	t.Run("deletes the branch", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
				DoAndReturn(removeDir(worktreeDir)),
			rt.git.EXPECT().DeleteBranch(ctx, rt.bareDir, "feature/foo", git.DeleteBranchOpt{Force: false}).Return(nil),
		)
		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: true})
		require.NoError(t, err)
	})

	t.Run("force deletes the branch", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: true}).
				DoAndReturn(removeDir(worktreeDir)),
			rt.git.EXPECT().DeleteBranch(ctx, rt.bareDir, "feature/foo", git.DeleteBranchOpt{Force: true}).Return(nil),
		)
		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: true, DeleteBranch: true})
		require.NoError(t, err)
	})
}

func TestRunRemoveCurrent(t *testing.T) {
	t.Run("removes the worktree of the current directory", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")
		require.NoError(t, os.MkdirAll(filepath.Join(worktreeDir, "sub"), 0o755))
		t.Chdir(filepath.Join(worktreeDir, "sub"))

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().Worktrees(ctx, rt.bareDir).Return([]git.Worktree{
				{Dir: filepath.Join(rt.projectDir, "main"), Branch: "main"},
				{Dir: worktreeDir, Branch: "feature/foo"},
			}, nil),
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false}).
				DoAndReturn(removeDir(worktreeDir)),
			rt.git.EXPECT().DeleteBranch(ctx, rt.bareDir, "feature/foo", git.DeleteBranchOpt{Force: false}).Return(nil),
			rt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(removeTestSession),
			rt.tmux.EXPECT().HasSession(ctx, removeTestSession).Return(true, nil),
			rt.tmux.EXPECT().Windows(ctx, removeTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@2", Name: "feature/foo"},
			}, nil),
			rt.tmux.EXPECT().KillWindow(ctx, tmux.WindowID("@2")).Return(nil),
		)

		err := rt.cmd.RunRemove(ctx, opt.None[string](), command.RemoveOpt{Force: false, DeleteBranch: true})
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(rt.projectDir, "feature"))
		assert.Contains(t, rt.log.String(), worktreeDir)
	})

	t.Run("closes the windows named after the directory of a detached worktree", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")
		t.Chdir(worktreeDir)

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		gomock.InOrder(
			rt.git.EXPECT().Worktrees(ctx, rt.bareDir).Return([]git.Worktree{
				{Dir: worktreeDir, Branch: ""},
			}, nil),
			rt.git.EXPECT().
				RemoveWorktree(ctx, rt.bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: true}).
				DoAndReturn(removeDir(worktreeDir)),
			rt.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(removeTestSession),
			rt.tmux.EXPECT().HasSession(ctx, removeTestSession).Return(true, nil),
			rt.tmux.EXPECT().Windows(ctx, removeTestSession).Return([]tmux.Window{
				{ID: "@2", Name: "feature/foo"},
			}, nil),
			rt.tmux.EXPECT().KillWindow(ctx, tmux.WindowID("@2")).Return(nil),
		)

		err := rt.cmd.RunRemove(ctx, opt.None[string](), command.RemoveOpt{Force: true, DeleteBranch: false})
		require.NoError(t, err)
	})

	t.Run("outside worktrees", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		t.Chdir(rt.projectDir)

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().Worktrees(ctx, rt.bareDir).Return([]git.Worktree{
			{Dir: filepath.Join(rt.projectDir, "main"), Branch: "main"},
		}, nil)

		// No removal is expected.
		err := rt.cmd.RunRemove(ctx, opt.None[string](), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorContains(t, err, "not in a worktree")
	})

	t.Run("refuses to delete the branch of a detached worktree", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "main")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().Worktrees(ctx, rt.bareDir).Return([]git.Worktree{
			{Dir: worktreeDir, Branch: ""},
		}, nil)

		// No removal is expected.
		err := rt.cmd.RunRemove(ctx, opt.None[string](), command.RemoveOpt{Force: false, DeleteBranch: true})
		require.ErrorContains(t, err, "detached")
		assert.DirExists(t, worktreeDir)
	})

	t.Run("Worktrees fails", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().Worktrees(ctx, rt.bareDir).Return(nil, assert.AnError)

		err := rt.cmd.RunRemove(ctx, opt.None[string](), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestRunRemoveErrors(t *testing.T) {
	t.Run("RootDir fails", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)

		rt.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("outside a repository", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		t.Chdir(filepath.Dir(rt.projectDir))

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)

		// No git calls are expected.
		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.Error(t, err)
	})

	t.Run("missing worktree", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)

		// No git calls are expected.
		err := rt.cmd.RunRemove(ctx, opt.Some("missing"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorContains(t, err, "no worktree")
	})

	t.Run("RemoveWorktree fails", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().RemoveWorktree(ctx, rt.bareDir, gomock.Any(), gomock.Any()).Return(assert.AnError)

		// No tmux calls are expected: the windows stay when the worktree does.
		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: false})
		require.ErrorIs(t, err, assert.AnError)
		assert.DirExists(t, filepath.Join(rt.projectDir, "feature", "foo"))
	})

	t.Run("DeleteBranch fails", func(t *testing.T) {
		ctx := t.Context()
		rt := newRemoveTest(t)
		worktreeDir := filepath.Join(rt.projectDir, "feature", "foo")

		rt.config.EXPECT().RootDir(ctx).Return(rt.rootDir, nil)
		rt.git.EXPECT().RemoveWorktree(ctx, rt.bareDir, worktreeDir, gomock.Any()).DoAndReturn(removeDir(worktreeDir))
		rt.git.EXPECT().DeleteBranch(ctx, rt.bareDir, "feature/foo", gomock.Any()).Return(assert.AnError)
		// The windows are closed anyway, as the worktree is gone.
		rt.expectNoSession(ctx)

		err := rt.cmd.RunRemove(ctx, opt.Some("feature/foo"), command.RemoveOpt{Force: false, DeleteBranch: true})
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, worktreeDir)
	})
}
