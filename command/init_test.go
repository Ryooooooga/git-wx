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

type initTest struct {
	cmd     *command.InitCommand
	config  *mockconfig.MockConfig
	git     *mockgit.MockGit
	tmux    *mocktmux.MockTmux
	log     *bytes.Buffer
	rootDir string
}

func newInitTest(t *testing.T) *initTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	return &initTest{
		cmd:     command.NewInitCommand(logger, cfg, g, tm),
		config:  cfg,
		git:     g,
		tmux:    tm,
		log:     &log,
		rootDir: t.TempDir(),
	}
}

// expectGit expects the git calls that create the repository and its worktree, and makes git init
// create the bare directory so that the cleanup on failure can be observed.
func (it *initTest) expectGit(ctx context.Context, projectDir string, branch string, remoteURL string) {
	bareDir := filepath.Join(projectDir, "project.git")

	gomock.InOrder(
		it.git.EXPECT().
			Init(ctx, bareDir, git.InitOpt{DefaultBranch: opt.Some(branch), Bare: true}).
			DoAndReturn(func(context.Context, string, git.InitOpt) error {
				return os.MkdirAll(bareDir, 0o755)
			}),
		it.git.EXPECT().
			AddRemote(ctx, bareDir, "origin", remoteURL).
			Return(nil),
		it.git.EXPECT().
			SetLocalConfig(ctx, bareDir, git.ConfigKey("remote.origin.fetch"), "+refs/heads/*:refs/remotes/origin/*").
			Return(nil),
		it.git.EXPECT().
			AddWorktree(ctx, bareDir, branch, filepath.Join(projectDir, branch), git.AddWorktreeOpt{Orphan: true, NoCheckout: false}).
			Return(nil),
	)
}

func TestRunInit(t *testing.T) {
	t.Parallel()

	t.Run("creates the repository and attaches to a new session", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)
		projectDir := filepath.Join(it.rootDir, "github.com", "user", "project")
		worktreeDir := filepath.Join(projectDir, "trunk")
		session := tmux.SessionName("github_com/user/project")

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("trunk", nil)
		it.expectGit(ctx, projectDir, "trunk", "https://github.com/user/project")
		gomock.InOrder(
			it.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session),
			it.tmux.EXPECT().HasSession(ctx, session).Return(false, nil),
			it.tmux.EXPECT().NewSession(ctx, session, "trunk", worktreeDir).Return(nil),
			it.tmux.EXPECT().AttachSession(ctx, session).Return(nil),
		)

		err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeAttach)
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(projectDir, "project.git"))
		assert.Contains(t, it.log.String(), worktreeDir)
	})

	t.Run("uses an SSH remote URL", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)
		projectDir := filepath.Join(it.rootDir, "gitlab.com", "user", "project")

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)
		it.expectGit(ctx, projectDir, "main", "ssh://git@gitlab.com/user/project.git")

		err := it.cmd.RunInit(ctx, "gitlab.com/user/project", true, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("uses the configured user for a bare project name", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)
		projectDir := filepath.Join(it.rootDir, "github.com", "alice", "project")

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().User(ctx).Return("alice", nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)
		it.expectGit(ctx, projectDir, "main", "https://github.com/alice/project")

		err := it.cmd.RunInit(ctx, "project", false, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("keeps the explicit URL as the remote", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)
		projectDir := filepath.Join(it.rootDir, "example.com", "user", "project")

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)
		it.expectGit(ctx, projectDir, "main", "ssh://git@example.com:2222/user/project.git")

		err := it.cmd.RunInit(ctx, "ssh://git@example.com:2222/user/project.git", false, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("succeeds with a warning when the session cannot be opened", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)
		projectDir := filepath.Join(it.rootDir, "github.com", "user", "project")
		session := tmux.SessionName("github_com/user/project")

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)
		it.expectGit(ctx, projectDir, "main", "https://github.com/user/project")
		it.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session)
		it.tmux.EXPECT().HasSession(ctx, session).Return(false, assert.AnError)

		err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeDetach)
		require.NoError(t, err)
		assert.DirExists(t, filepath.Join(projectDir, "project.git"), "the repository must be kept")
		assert.Contains(t, it.log.String(), "level=WARN")
		assert.Contains(t, it.log.String(), "failed to open the session")
	})
}

func TestRunInitConfigErrors(t *testing.T) {
	t.Parallel()

	t.Run("RootDir fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)

		it.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("User fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().User(ctx).Return("", assert.AnError)

		err := it.cmd.RunInit(ctx, "project", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("invalid repository", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)

		err := it.cmd.RunInit(ctx, "a/b/c/d", false, command.SessionModeAttach)
		require.Error(t, err)
	})

	t.Run("DefaultBranch fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		it := newInitTest(t)

		it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
		it.config.EXPECT().DefaultBranch(ctx).Return("", assert.AnError)

		err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
		assert.NoDirExists(t, filepath.Join(it.rootDir, "github.com"))
	})
}

func TestRunInitFailsWhenProjectExists(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	it := newInitTest(t)
	projectDir := filepath.Join(it.rootDir, "github.com", "user", "project")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "file"), nil, 0o600))

	it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
	it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)

	// No git or tmux calls are expected.
	err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeAttach)
	require.Error(t, err)
	assert.FileExists(t, filepath.Join(projectDir, "file"), "the existing project must be kept")
}

func TestRunInitGitErrors(t *testing.T) {
	t.Parallel()

	const (
		initStep = iota
		addRemoteStep
		setLocalConfigStep
		addWorktreeStep
	)

	tests := []struct {
		name     string
		failStep int
	}{
		{name: "Init fails", failStep: initStep},
		{name: "AddRemote fails", failStep: addRemoteStep},
		{name: "SetLocalConfig fails", failStep: setLocalConfigStep},
		{name: "AddWorktree fails", failStep: addWorktreeStep},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			it := newInitTest(t)
			projectDir := filepath.Join(it.rootDir, "github.com", "user", "project")
			bareDir := filepath.Join(projectDir, "project.git")

			errAt := func(step int) error {
				if step == tt.failStep {
					return assert.AnError
				}
				return nil
			}

			it.config.EXPECT().RootDir(ctx).Return(it.rootDir, nil)
			it.config.EXPECT().DefaultBranch(ctx).Return("main", nil)

			calls := []any{
				it.git.EXPECT().
					Init(ctx, bareDir, gomock.Any()).
					DoAndReturn(func(context.Context, string, git.InitOpt) error {
						require.NoError(t, os.MkdirAll(bareDir, 0o755))
						return errAt(initStep)
					}),
				it.git.EXPECT().AddRemote(ctx, bareDir, gomock.Any(), gomock.Any()).Return(errAt(addRemoteStep)),
				it.git.EXPECT().SetLocalConfig(ctx, bareDir, gomock.Any(), gomock.Any()).Return(errAt(setLocalConfigStep)),
				it.git.EXPECT().AddWorktree(ctx, bareDir, gomock.Any(), gomock.Any(), gomock.Any()).Return(errAt(addWorktreeStep)),
			}
			// The steps after the failing one must not be called.
			gomock.InOrder(calls[:tt.failStep+1]...)
			for _, call := range calls[tt.failStep+1:] {
				call.(*gomock.Call).Times(0)
			}

			// No tmux calls are expected.
			err := it.cmd.RunInit(ctx, "user/project", false, command.SessionModeAttach)
			require.ErrorIs(t, err, assert.AnError)
			assert.NoDirExists(t, projectDir, "the project directory must be removed")
			assert.NoDirExists(t, filepath.Join(it.rootDir, "github.com"), "the parents it created must be removed")
			assert.DirExists(t, it.rootDir)
		})
	}
}
