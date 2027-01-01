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
)

// addTest sets up a project directory with a worktree of main, and changes the current directory
// to that worktree. As RunAdd reads the current directory, tests that use it cannot run in
// parallel.
type addTest struct {
	cmd        *command.AddCommand
	config     *mockconfig.MockConfig
	git        *mockgit.MockGit
	tmux       *mocktmux.MockTmux
	log        *bytes.Buffer
	rootDir    string
	projectDir string
	bareDir    string
}

func newAddTest(t *testing.T) *addTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	// The root directory may be a symlink, as a temporary directory is on macOS: paths are expected
	// with symlinks resolved.
	rootDir := t.TempDir()
	resolvedRootDir, err := filepath.EvalSymlinks(rootDir)
	require.NoError(t, err)

	projectDir := filepath.Join(resolvedRootDir, "github.com", "user", "project")
	bareDir := filepath.Join(projectDir, "project.git")
	require.NoError(t, os.MkdirAll(bareDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(projectDir, "main"), 0o755))

	t.Chdir(filepath.Join(rootDir, "github.com", "user", "project", "main"))

	return &addTest{
		cmd:        command.NewAddCommand(logger, cfg, g, tm),
		config:     cfg,
		git:        g,
		tmux:       tm,
		log:        &log,
		rootDir:    rootDir,
		projectDir: projectDir,
		bareDir:    bareDir,
	}
}

// expectUntilBranchExists expects the calls before the branch is chosen.
func (at *addTest) expectUntilBranchExists(ctx context.Context, branch string, exists bool) {
	at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)
	gomock.InOrder(
		at.git.EXPECT().Fetch(ctx, at.bareDir, "origin").Return(nil),
		at.git.EXPECT().BranchExists(ctx, at.bareDir, branch).Return(exists, nil),
	)
}

// expectWorktrees expects the worktrees to be listed: the one of main, which the current directory
// is in unless a test changes it.
func (at *addTest) expectWorktrees(ctx context.Context) {
	at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{
		{Dir: filepath.Join(at.projectDir, "main"), Branch: "main"},
	}, nil)
}

func TestRunAdd(t *testing.T) {
	t.Run("adds a worktree of the local branch", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		worktreeDir := filepath.Join(at.projectDir, "feature", "foo")

		at.expectUntilBranchExists(ctx, "feature/foo", true)
		at.git.EXPECT().
			AddWorktree(ctx, at.bareDir, "feature/foo", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).
			Return(nil)

		err := at.cmd.RunAdd(ctx, "feature/foo", command.SessionModeNone)
		require.NoError(t, err)
		assert.Contains(t, at.log.String(), worktreeDir)
	})

	t.Run("creates a branch tracking the remote branch", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "feature", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "feature").Return(true, nil),
			at.git.EXPECT().
				AddWorktreeNewBranch(ctx, at.bareDir, "feature", filepath.Join(at.projectDir, "feature"), git.NewBranchOpt{
					StartPoint: "origin/feature",
					Track:      true,
				}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("creates a new branch from the HEAD of the current worktree", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		// From a subdirectory of the worktree.
		require.NoError(t, os.MkdirAll(filepath.Join(at.projectDir, "main", "sub"), 0o755))
		t.Chdir(filepath.Join(at.projectDir, "main", "sub"))
		require.NoError(t, os.MkdirAll(filepath.Join(at.projectDir, "mai"), 0o755))

		at.expectUntilBranchExists(ctx, "new", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil),
			at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{
				// A worktree whose directory is a prefix of the current one's name is not it.
				{Dir: filepath.Join(at.projectDir, "mai"), Branch: "mai"},
				{Dir: filepath.Join(at.projectDir, "main"), Branch: "main"},
			}, nil),
			at.git.EXPECT().HeadCommit(ctx, filepath.Join(at.projectDir, "main")).Return("0123abc", true, nil),
			at.git.EXPECT().
				AddWorktreeNewBranch(ctx, at.bareDir, "new", filepath.Join(at.projectDir, "new"), git.NewBranchOpt{
					StartPoint: "0123abc",
					Track:      false,
				}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("adds an orphan worktree when the HEAD of the current worktree has no commit", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "new", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil),
			at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{
				{Dir: filepath.Join(at.projectDir, "main"), Branch: "main"},
			}, nil),
			at.git.EXPECT().HeadCommit(ctx, filepath.Join(at.projectDir, "main")).Return("", false, nil),
			at.git.EXPECT().
				AddWorktree(ctx, at.bareDir, "new", filepath.Join(at.projectDir, "new"), git.AddWorktreeOpt{Orphan: true, NoCheckout: false}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("creates a new branch from the remote default branch outside worktrees", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(at.projectDir)

		at.expectUntilBranchExists(ctx, "new", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil),
			at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{
				{Dir: filepath.Join(at.projectDir, "main"), Branch: "main"},
			}, nil),
			at.git.EXPECT().HeadBranch(ctx, at.bareDir).Return("main", nil),
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "main").Return(true, nil),
			at.git.EXPECT().
				AddWorktreeNewBranch(ctx, at.bareDir, "new", filepath.Join(at.projectDir, "new"), git.NewBranchOpt{
					StartPoint: "origin/main",
					Track:      false,
				}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("creates a new branch from the local default branch without a remote one outside worktrees", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(at.projectDir)

		at.expectUntilBranchExists(ctx, "new", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil),
			at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{}, nil),
			at.git.EXPECT().HeadBranch(ctx, at.bareDir).Return("main", nil),
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "main").Return(false, nil),
			at.git.EXPECT().BranchExists(ctx, at.bareDir, "main").Return(true, nil),
			at.git.EXPECT().
				AddWorktreeNewBranch(ctx, at.bareDir, "new", filepath.Join(at.projectDir, "new"), git.NewBranchOpt{
					StartPoint: "main",
					Track:      false,
				}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("adds an orphan worktree when the default branch has no commit outside worktrees", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(at.projectDir)

		at.expectUntilBranchExists(ctx, "new", false)
		gomock.InOrder(
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil),
			at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{}, nil),
			at.git.EXPECT().HeadBranch(ctx, at.bareDir).Return("main", nil),
			at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "main").Return(false, nil),
			at.git.EXPECT().BranchExists(ctx, at.bareDir, "main").Return(false, nil),
			at.git.EXPECT().
				AddWorktree(ctx, at.bareDir, "new", filepath.Join(at.projectDir, "new"), git.AddWorktreeOpt{Orphan: true, NoCheckout: false}).
				Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("continues with a warning when fetch fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)
		gomock.InOrder(
			at.git.EXPECT().Fetch(ctx, at.bareDir, "origin").Return(assert.AnError),
			at.git.EXPECT().BranchExists(ctx, at.bareDir, "feature").Return(true, nil),
			at.git.EXPECT().AddWorktree(ctx, at.bareDir, "feature", filepath.Join(at.projectDir, "feature"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeNone)
		require.NoError(t, err)
		assert.Contains(t, at.log.String(), "level=WARN")
		assert.Contains(t, at.log.String(), "failed to fetch")
	})

	t.Run("works from the project directory", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(at.projectDir)

		at.expectUntilBranchExists(ctx, "feature", true)
		at.git.EXPECT().AddWorktree(ctx, at.bareDir, "feature", filepath.Join(at.projectDir, "feature"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("opens a window in the existing session", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		worktreeDir := filepath.Join(at.projectDir, "feature")
		session := tmux.SessionName("github_com/user/project")

		at.expectUntilBranchExists(ctx, "feature", true)
		at.git.EXPECT().AddWorktree(ctx, at.bareDir, "feature", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil)
		gomock.InOrder(
			at.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session),
			at.tmux.EXPECT().HasSession(ctx, session).Return(true, nil),
			at.tmux.EXPECT().NewWindow(ctx, session, "feature", worktreeDir).Return(tmux.WindowID("@2"), nil),
			at.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@2")).Return(nil),
			at.tmux.EXPECT().AttachSession(ctx, session).Return(nil),
		)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.NoError(t, err)
	})

	t.Run("succeeds with a warning when the window cannot be opened", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		session := tmux.SessionName("github_com/user/project")

		at.expectUntilBranchExists(ctx, "feature", true)
		at.git.EXPECT().AddWorktree(ctx, at.bareDir, "feature", gomock.Any(), gomock.Any()).Return(nil)
		at.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session)
		at.tmux.EXPECT().HasSession(ctx, session).Return(false, assert.AnError)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeDetach)
		require.NoError(t, err)
		assert.Contains(t, at.log.String(), "level=WARN")
		assert.Contains(t, at.log.String(), "failed to open the window")
	})
}

func TestRunAddErrors(t *testing.T) {
	t.Run("RootDir fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("outside a repository", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(filepath.Dir(at.projectDir))

		at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)

		// No git or tmux calls are expected.
		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.Error(t, err)
	})

	t.Run("outside the root directory", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(t.TempDir())

		at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.Error(t, err)
	})

	t.Run("missing root directory", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.config.EXPECT().RootDir(ctx).Return(filepath.Join(at.rootDir, "missing"), nil)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.Error(t, err)
	})

	t.Run("worktree already exists", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)

		// No git or tmux calls are expected.
		err := at.cmd.RunAdd(ctx, "main", command.SessionModeAttach)
		require.ErrorContains(t, err, "already exists")
	})

	t.Run("BranchExists fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.config.EXPECT().RootDir(ctx).Return(at.rootDir, nil)
		at.git.EXPECT().Fetch(ctx, at.bareDir, "origin").Return(nil)
		at.git.EXPECT().BranchExists(ctx, at.bareDir, "feature").Return(false, assert.AnError)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("RemoteBranchExists fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "feature", false)
		at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "feature").Return(false, assert.AnError)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("Worktrees fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "new", false)
		at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil)
		at.git.EXPECT().Worktrees(ctx, at.bareDir).Return(nil, assert.AnError)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("HeadCommit fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "new", false)
		at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil)
		at.expectWorktrees(ctx)
		at.git.EXPECT().HeadCommit(ctx, filepath.Join(at.projectDir, "main")).Return("", false, assert.AnError)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("HeadBranch fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)
		t.Chdir(at.projectDir)

		at.expectUntilBranchExists(ctx, "new", false)
		at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "new").Return(false, nil)
		at.git.EXPECT().Worktrees(ctx, at.bareDir).Return([]git.Worktree{}, nil)
		at.git.EXPECT().HeadBranch(ctx, at.bareDir).Return("", assert.AnError)

		err := at.cmd.RunAdd(ctx, "new", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("AddWorktree fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "feature", true)
		at.git.EXPECT().AddWorktree(ctx, at.bareDir, "feature", gomock.Any(), gomock.Any()).Return(assert.AnError)

		// No tmux calls are expected.
		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("AddWorktreeNewBranch fails", func(t *testing.T) {
		ctx := t.Context()
		at := newAddTest(t)

		at.expectUntilBranchExists(ctx, "feature", false)
		at.git.EXPECT().RemoteBranchExists(ctx, at.bareDir, "origin", "feature").Return(true, nil)
		at.git.EXPECT().AddWorktreeNewBranch(ctx, at.bareDir, "feature", gomock.Any(), gomock.Any()).Return(assert.AnError)

		err := at.cmd.RunAdd(ctx, "feature", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})
}
