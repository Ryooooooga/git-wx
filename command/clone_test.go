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

type cloneTest struct {
	cmd     *command.CloneCommand
	config  *mockconfig.MockConfig
	git     *mockgit.MockGit
	tmux    *mocktmux.MockTmux
	log     *bytes.Buffer
	rootDir string
}

func newCloneTest(t *testing.T) *cloneTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	return &cloneTest{
		cmd:     command.NewCloneCommand(logger, cfg, g, tm),
		config:  cfg,
		git:     g,
		tmux:    tm,
		log:     &log,
		rootDir: t.TempDir(),
	}
}

// expectClone expects git to clone remoteURL into the project directory, and makes the clone
// create the bare directory so that the cleanup on failure can be observed.
func (ct *cloneTest) expectClone(ctx context.Context, projectDir string, remoteURL string) string {
	bareDir := filepath.Join(projectDir, "project.git")

	gomock.InOrder(
		ct.git.EXPECT().
			Clone(ctx, remoteURL, bareDir, git.CloneOpt{Bare: true}).
			DoAndReturn(func(context.Context, string, string, git.CloneOpt) error {
				return os.MkdirAll(bareDir, 0o755)
			}),
		ct.git.EXPECT().
			SetLocalConfig(ctx, bareDir, git.ConfigKey("remote.origin.fetch"), "+refs/heads/*:refs/remotes/origin/*").
			Return(nil),
		ct.git.EXPECT().
			Fetch(ctx, bareDir, "origin").
			Return(nil),
	)

	return bareDir
}

func TestRunClone(t *testing.T) {
	t.Parallel()

	t.Run("keeps only the default branch and attaches to a new session", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)
		projectDir := filepath.Join(ct.rootDir, "github.com", "user", "project")
		session := tmux.SessionName("github_com/user/project")

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		bareDir := ct.expectClone(ctx, projectDir, "https://github.com/user/project")
		gomock.InOrder(
			ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("develop", nil),
			ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{"develop", "feature/foo", "other"}, nil),
			ct.git.EXPECT().DeleteBranch(ctx, bareDir, "feature/foo", git.DeleteBranchOpt{Force: true}).Return(nil),
			ct.git.EXPECT().DeleteBranch(ctx, bareDir, "other", git.DeleteBranchOpt{Force: true}).Return(nil),
			ct.git.EXPECT().BranchExists(ctx, bareDir, "develop").Return(true, nil),
			ct.git.EXPECT().SetUpstream(ctx, bareDir, "develop", "origin/develop").Return(nil),
			ct.git.EXPECT().
				AddWorktree(ctx, bareDir, "develop", filepath.Join(projectDir, "develop"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).
				Return(nil),
		)
		gomock.InOrder(
			ct.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session),
			ct.tmux.EXPECT().HasSession(ctx, session).Return(false, nil),
			ct.tmux.EXPECT().NewSession(ctx, session, "develop", filepath.Join(projectDir, "develop")).Return(nil),
			ct.tmux.EXPECT().AttachSession(ctx, session).Return(nil),
		)

		err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeAttach)
		require.NoError(t, err)
		assert.DirExists(t, bareDir)
		assert.Contains(t, ct.log.String(), filepath.Join(projectDir, "develop"))
	})

	t.Run("adds an orphan worktree for an empty repository", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)
		projectDir := filepath.Join(ct.rootDir, "github.com", "user", "project")

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		bareDir := ct.expectClone(ctx, projectDir, "https://github.com/user/project")
		gomock.InOrder(
			ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("main", nil),
			ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{}, nil),
			ct.git.EXPECT().BranchExists(ctx, bareDir, "main").Return(false, nil),
			ct.git.EXPECT().
				AddWorktree(ctx, bareDir, "main", filepath.Join(projectDir, "main"), git.AddWorktreeOpt{Orphan: true, NoCheckout: false}).
				Return(nil),
		)

		// No upstream is set for the unborn branch.
		err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("clones from an SSH URL", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)
		projectDir := filepath.Join(ct.rootDir, "github.com", "alice", "project")

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		ct.config.EXPECT().User(ctx).Return("alice", nil)
		bareDir := ct.expectClone(ctx, projectDir, "ssh://git@github.com/alice/project.git")
		ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("main", nil)
		ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{"main"}, nil)
		ct.git.EXPECT().BranchExists(ctx, bareDir, "main").Return(true, nil)
		ct.git.EXPECT().SetUpstream(ctx, bareDir, "main", "origin/main").Return(nil)
		ct.git.EXPECT().AddWorktree(ctx, bareDir, "main", filepath.Join(projectDir, "main"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil)

		err := ct.cmd.RunClone(ctx, "project", true, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("clones from the explicit URL", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)
		projectDir := filepath.Join(ct.rootDir, "example.com", "user", "project")

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		bareDir := ct.expectClone(ctx, projectDir, "git@example.com:user/project.git")
		ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("main", nil)
		ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{"main"}, nil)
		ct.git.EXPECT().BranchExists(ctx, bareDir, "main").Return(true, nil)
		ct.git.EXPECT().SetUpstream(ctx, bareDir, "main", "origin/main").Return(nil)
		ct.git.EXPECT().AddWorktree(ctx, bareDir, "main", filepath.Join(projectDir, "main"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil)

		err := ct.cmd.RunClone(ctx, "git@example.com:user/project.git", true, command.SessionModeNone)
		require.NoError(t, err)
	})

	t.Run("succeeds with a warning when the session cannot be opened", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)
		projectDir := filepath.Join(ct.rootDir, "github.com", "user", "project")
		session := tmux.SessionName("github_com/user/project")

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		bareDir := ct.expectClone(ctx, projectDir, "https://github.com/user/project")
		ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("main", nil)
		ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{"main"}, nil)
		ct.git.EXPECT().BranchExists(ctx, bareDir, "main").Return(true, nil)
		ct.git.EXPECT().SetUpstream(ctx, bareDir, "main", "origin/main").Return(nil)
		ct.git.EXPECT().AddWorktree(ctx, bareDir, "main", filepath.Join(projectDir, "main"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false}).Return(nil)
		ct.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(session)
		ct.tmux.EXPECT().HasSession(ctx, session).Return(true, nil)
		ct.tmux.EXPECT().AttachSession(ctx, session).Return(assert.AnError)

		err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeAttach)
		require.NoError(t, err)
		assert.DirExists(t, bareDir, "the repository must be kept")
		assert.Contains(t, ct.log.String(), "level=WARN")
		assert.Contains(t, ct.log.String(), "failed to open the session")
	})
}

func TestRunCloneConfigErrors(t *testing.T) {
	t.Parallel()

	t.Run("RootDir fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)

		ct.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("User fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		ct.config.EXPECT().User(ctx).Return("", assert.AnError)

		err := ct.cmd.RunClone(ctx, "project", false, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("invalid repository", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ct := newCloneTest(t)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)

		err := ct.cmd.RunClone(ctx, "https://github.com/user", false, command.SessionModeAttach)
		require.Error(t, err)
	})
}

func TestRunCloneFailsWhenProjectExists(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	ct := newCloneTest(t)
	projectDir := filepath.Join(ct.rootDir, "github.com", "user", "project")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "file"), nil, 0o600))

	ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)

	// No git or tmux calls are expected.
	err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeAttach)
	require.Error(t, err)
	assert.FileExists(t, filepath.Join(projectDir, "file"), "the existing project must be kept")
}

func TestRunCloneGitErrors(t *testing.T) {
	t.Parallel()

	const (
		cloneStep = iota
		setLocalConfigStep
		fetchStep
		headBranchStep
		localBranchesStep
		deleteBranchStep
		branchExistsStep
		setUpstreamStep
		addWorktreeStep
	)

	tests := []struct {
		name     string
		failStep int
	}{
		{name: "Clone fails", failStep: cloneStep},
		{name: "SetLocalConfig fails", failStep: setLocalConfigStep},
		{name: "Fetch fails", failStep: fetchStep},
		{name: "HeadBranch fails", failStep: headBranchStep},
		{name: "LocalBranches fails", failStep: localBranchesStep},
		{name: "DeleteBranch fails", failStep: deleteBranchStep},
		{name: "BranchExists fails", failStep: branchExistsStep},
		{name: "SetUpstream fails", failStep: setUpstreamStep},
		{name: "AddWorktree fails", failStep: addWorktreeStep},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ct := newCloneTest(t)
			projectDir := filepath.Join(ct.rootDir, "github.com", "user", "project")
			bareDir := filepath.Join(projectDir, "project.git")

			errAt := func(step int) error {
				if step == tt.failStep {
					return assert.AnError
				}
				return nil
			}

			ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)

			calls := []*gomock.Call{
				ct.git.EXPECT().
					Clone(ctx, gomock.Any(), bareDir, gomock.Any()).
					DoAndReturn(func(context.Context, string, string, git.CloneOpt) error {
						require.NoError(t, os.MkdirAll(bareDir, 0o755))
						return errAt(cloneStep)
					}),
				ct.git.EXPECT().SetLocalConfig(ctx, bareDir, gomock.Any(), gomock.Any()).Return(errAt(setLocalConfigStep)),
				ct.git.EXPECT().Fetch(ctx, bareDir, gomock.Any()).Return(errAt(fetchStep)),
				ct.git.EXPECT().HeadBranch(ctx, bareDir).Return("main", errAt(headBranchStep)),
				ct.git.EXPECT().LocalBranches(ctx, bareDir).Return([]string{"main", "other"}, errAt(localBranchesStep)),
				ct.git.EXPECT().DeleteBranch(ctx, bareDir, "other", git.DeleteBranchOpt{Force: true}).Return(errAt(deleteBranchStep)),
				ct.git.EXPECT().BranchExists(ctx, bareDir, "main").Return(true, errAt(branchExistsStep)),
				ct.git.EXPECT().SetUpstream(ctx, bareDir, gomock.Any(), gomock.Any()).Return(errAt(setUpstreamStep)),
				ct.git.EXPECT().AddWorktree(ctx, bareDir, gomock.Any(), gomock.Any(), gomock.Any()).Return(errAt(addWorktreeStep)),
			}
			// The steps after the failing one must not be called.
			for i, call := range calls {
				switch {
				case i > tt.failStep:
					call.Times(0)
				case i > 0:
					call.After(calls[i-1])
				}
			}

			// No tmux calls are expected.
			err := ct.cmd.RunClone(ctx, "user/project", false, command.SessionModeAttach)
			require.ErrorIs(t, err, assert.AnError)
			assert.NoDirExists(t, projectDir, "the project directory must be removed")
			assert.NoDirExists(t, filepath.Join(ct.rootDir, "github.com"), "the parents it created must be removed")
			assert.DirExists(t, ct.rootDir)
		})
	}
}
