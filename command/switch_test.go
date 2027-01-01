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

const switchTestSession tmux.SessionName = "github_com/user/project"

// switchTest sets up a project directory with worktrees of main and feature/foo, and changes the
// current directory to the worktree of main. As RunSwitch reads the current directory, tests that
// use it cannot run in parallel.
type switchTest struct {
	cmd        *command.SwitchCommand
	config     *mockconfig.MockConfig
	git        *mockgit.MockGit
	tmux       *mocktmux.MockTmux
	log        *bytes.Buffer
	rootDir    string
	projectDir string
	bareDir    string
}

func newSwitchTest(t *testing.T) *switchTest {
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
	for _, dir := range []string{"project.git", "main", "feature/foo"} {
		require.NoError(t, os.MkdirAll(filepath.Join(projectDir, dir), 0o755))
	}

	t.Chdir(filepath.Join(rootDir, "github.com", "user", "project", "main"))

	return &switchTest{
		cmd:        command.NewSwitchCommand(logger, cfg, g, tm),
		config:     cfg,
		git:        g,
		tmux:       tm,
		log:        &log,
		rootDir:    rootDir,
		projectDir: projectDir,
		bareDir:    filepath.Join(projectDir, "project.git"),
	}
}

func (st *switchTest) dir(worktree string) string {
	return filepath.Join(st.projectDir, worktree)
}

// expectWorktrees expects the worktrees to be listed: those of main and feature/foo.
func (st *switchTest) expectWorktrees(ctx context.Context) {
	gomock.InOrder(
		st.git.EXPECT().Worktrees(ctx, st.bareDir).Return([]git.Worktree{
			{Dir: st.dir("main"), Branch: "main"},
			{Dir: st.dir("feature/foo"), Branch: "feature/foo"},
		}, nil),
		st.git.EXPECT().HeadBranch(ctx, st.bareDir).Return("main", nil),
	)
}

// expectExistingSession expects the session to have a window for each worktree, as listed twice:
// when the missing windows are added and when the window is looked for.
func (st *switchTest) expectExistingSession(ctx context.Context) {
	windows := []tmux.Window{
		{ID: "@1", Name: "main"},
		{ID: "@2", Name: "feature/foo"},
	}
	gomock.InOrder(
		st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession),
		st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(true, nil),
		st.tmux.EXPECT().Windows(ctx, switchTestSession).Return(windows, nil),
		st.tmux.EXPECT().Windows(ctx, switchTestSession).Return(windows, nil),
	)
}

func TestRunSwitch(t *testing.T) {
	t.Run("opens the session, selects the window and attaches", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		gomock.InOrder(
			st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession),
			st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(false, nil),
			st.tmux.EXPECT().NewSession(ctx, switchTestSession, "main", st.dir("main")).Return(nil),
			st.tmux.EXPECT().NewWindow(ctx, switchTestSession, "feature/foo", st.dir("feature/foo")).Return(tmux.WindowID("@2"), nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@2", Name: "feature/foo"},
			}, nil),
			st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@2")).Return(nil),
			st.tmux.EXPECT().AttachSession(ctx, switchTestSession).Return(nil),
		)

		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeAttach)
		require.NoError(t, err)
		assert.Contains(t, st.log.String(), st.dir("feature/foo"))
	})

	t.Run("only selects the window in the existing session with detach", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		st.expectExistingSession(ctx)
		st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@1")).Return(nil)

		// No attach is expected.
		err := st.cmd.RunSwitch(ctx, "main", false, command.SessionModeDetach)
		require.NoError(t, err)
	})

	t.Run("selects the window of the branch checked out in the worktree", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		gomock.InOrder(
			st.git.EXPECT().Worktrees(ctx, st.bareDir).Return([]git.Worktree{
				{Dir: st.dir("main"), Branch: "main"},
				{Dir: st.dir("feature/foo"), Branch: "other"},
			}, nil),
			st.git.EXPECT().HeadBranch(ctx, st.bareDir).Return("main", nil),
		)
		windows := []tmux.Window{{ID: "@1", Name: "main"}, {ID: "@3", Name: "other"}}
		gomock.InOrder(
			st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession),
			st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(true, nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return(windows, nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return(windows, nil),
			st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@3")).Return(nil),
		)

		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeDetach)
		require.NoError(t, err)
	})

	t.Run("adds the worktree first with create", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)
		newDir := st.dir("new")

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		gomock.InOrder(
			st.git.EXPECT().Fetch(ctx, st.bareDir, "origin").Return(nil),
			st.git.EXPECT().BranchExists(ctx, st.bareDir, "new").Return(true, nil),
			st.git.EXPECT().
				AddWorktree(ctx, st.bareDir, "new", newDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).
				DoAndReturn(func(context.Context, string, string, string, git.AddWorktreeOpt) error {
					return os.Mkdir(newDir, 0o755)
				}),
			st.git.EXPECT().Worktrees(ctx, st.bareDir).Return([]git.Worktree{
				{Dir: st.dir("main"), Branch: "main"},
				{Dir: newDir, Branch: "new"},
			}, nil),
			st.git.EXPECT().HeadBranch(ctx, st.bareDir).Return("main", nil),
		)
		gomock.InOrder(
			st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession),
			st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(true, nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return([]tmux.Window{{ID: "@1", Name: "main"}}, nil),
			st.tmux.EXPECT().NewWindow(ctx, switchTestSession, "new", newDir).Return(tmux.WindowID("@4"), nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@4", Name: "new"},
			}, nil),
			st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@4")).Return(nil),
			st.tmux.EXPECT().AttachSession(ctx, switchTestSession).Return(nil),
		)

		err := st.cmd.RunSwitch(ctx, "new", true, command.SessionModeAttach)
		require.NoError(t, err)
		assert.Contains(t, st.log.String(), newDir)
	})

	t.Run("does not touch tmux with none", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)

		err := st.cmd.RunSwitch(ctx, "main", false, command.SessionModeNone)
		require.NoError(t, err)
	})
}

func TestRunSwitchErrors(t *testing.T) {
	t.Run("RootDir fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := st.cmd.RunSwitch(ctx, "main", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("missing worktree", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)

		// No git or tmux calls are expected.
		err := st.cmd.RunSwitch(ctx, "missing", false, command.SessionModeAttach)
		require.ErrorContains(t, err, "no worktree")
	})

	t.Run("existing worktree with create", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)

		// No git or tmux calls are expected.
		err := st.cmd.RunSwitch(ctx, "main", true, command.SessionModeAttach)
		require.ErrorContains(t, err, "already exists")
	})

	t.Run("adding the worktree fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.git.EXPECT().Fetch(ctx, st.bareDir, "origin").Return(nil)
		st.git.EXPECT().BranchExists(ctx, st.bareDir, "new").Return(false, assert.AnError)

		// No tmux calls are expected.
		err := st.cmd.RunSwitch(ctx, "new", true, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, st.dir("new"))
	})

	t.Run("Worktrees fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.git.EXPECT().Worktrees(ctx, st.bareDir).Return(nil, assert.AnError)

		err := st.cmd.RunSwitch(ctx, "main", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("directory that is not a worktree", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		gomock.InOrder(
			st.git.EXPECT().Worktrees(ctx, st.bareDir).Return([]git.Worktree{{Dir: st.dir("main"), Branch: "main"}}, nil),
			st.git.EXPECT().HeadBranch(ctx, st.bareDir).Return("main", nil),
		)

		// No tmux calls are expected.
		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeAttach)
		require.ErrorContains(t, err, "is not a worktree")
	})

	t.Run("opening the windows fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession)
		st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(false, assert.AnError)

		err := st.cmd.RunSwitch(ctx, "main", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("no window of the worktree", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		gomock.InOrder(
			st.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(switchTestSession),
			st.tmux.EXPECT().HasSession(ctx, switchTestSession).Return(true, nil),
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@2", Name: "feature/foo"},
			}, nil),
			// The window is closed in between.
			st.tmux.EXPECT().Windows(ctx, switchTestSession).Return([]tmux.Window{{ID: "@1", Name: "main"}}, nil),
		)

		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeAttach)
		require.ErrorContains(t, err, "no window feature/foo")
	})

	t.Run("SelectWindow fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		st.expectExistingSession(ctx)
		st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@2")).Return(assert.AnError)

		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("AttachSession fails", func(t *testing.T) {
		ctx := t.Context()
		st := newSwitchTest(t)

		st.config.EXPECT().RootDir(ctx).Return(st.rootDir, nil)
		st.expectWorktrees(ctx)
		st.expectExistingSession(ctx)
		st.tmux.EXPECT().SelectWindow(ctx, tmux.WindowID("@2")).Return(nil)
		st.tmux.EXPECT().AttachSession(ctx, switchTestSession).Return(assert.AnError)

		err := st.cmd.RunSwitch(ctx, "feature/foo", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})
}
