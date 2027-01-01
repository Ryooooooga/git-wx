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

const openTestSession tmux.SessionName = "github_com/user/project"

// openTest sets up a root directory with the repository github.com/user/project and others whose
// names share parts with it.
type openTest struct {
	cmd        *command.OpenCommand
	config     *mockconfig.MockConfig
	git        *mockgit.MockGit
	tmux       *mocktmux.MockTmux
	log        *bytes.Buffer
	rootDir    string
	projectDir string
	bareDir    string
}

func newOpenTest(t *testing.T) *openTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)

	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	rootDir := t.TempDir()
	for _, dir := range []string{
		"github.com/user/project/project.git",
		"github.com/user/tool/tool.git",
		"github.com/other/tool/tool.git",
		"example.com/user/project-2/project-2.git",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, dir), 0o755))
	}
	projectDir := filepath.Join(rootDir, "github.com", "user", "project")

	return &openTest{
		cmd:        command.NewOpenCommand(logger, cfg, g, tm),
		config:     cfg,
		git:        g,
		tmux:       tm,
		log:        &log,
		rootDir:    rootDir,
		projectDir: projectDir,
		bareDir:    filepath.Join(projectDir, "project.git"),
	}
}

func (ot *openTest) dir(worktree string) string {
	return filepath.Join(ot.projectDir, worktree)
}

// expectWorktrees expects the worktrees of github.com/user/project to be listed in the order git
// may give: not the default branch main first.
func (ot *openTest) expectWorktrees(ctx context.Context) {
	ot.config.EXPECT().RootDir(ctx).Return(ot.rootDir, nil)
	gomock.InOrder(
		ot.git.EXPECT().Worktrees(ctx, ot.bareDir).Return([]git.Worktree{
			{Dir: ot.dir("feature/foo"), Branch: "feature/foo"},
			{Dir: ot.dir("main"), Branch: "main"},
			{Dir: ot.dir("detached"), Branch: ""},
		}, nil),
		ot.git.EXPECT().HeadBranch(ctx, ot.bareDir).Return("main", nil),
	)
}

func TestRunOpen(t *testing.T) {
	t.Parallel()

	t.Run("creates the session with the default branch first and attaches to it", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.expectWorktrees(ctx)
		gomock.InOrder(
			ot.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(openTestSession),
			ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(false, nil),
			ot.tmux.EXPECT().NewSession(ctx, openTestSession, "main", ot.dir("main")).Return(nil),
			ot.tmux.EXPECT().NewWindow(ctx, openTestSession, "detached", ot.dir("detached")).Return(tmux.WindowID("@2"), nil),
			ot.tmux.EXPECT().NewWindow(ctx, openTestSession, "feature/foo", ot.dir("feature/foo")).Return(tmux.WindowID("@3"), nil),
			ot.tmux.EXPECT().AttachSession(ctx, openTestSession).Return(nil),
		)

		err := ot.cmd.RunOpen(ctx, "github.com/user/project", command.SessionModeAttach)
		require.NoError(t, err)
		assert.Contains(t, ot.log.String(), ot.dir("main"))
	})

	t.Run("adds only the missing windows to the existing session", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.expectWorktrees(ctx)
		gomock.InOrder(
			ot.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(openTestSession),
			ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(true, nil),
			ot.tmux.EXPECT().Windows(ctx, openTestSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@5", Name: "feature/foo"},
				{ID: "@6", Name: "other"},
			}, nil),
			ot.tmux.EXPECT().NewWindow(ctx, openTestSession, "detached", ot.dir("detached")).Return(tmux.WindowID("@7"), nil),
		)

		// Detached: no attach is expected.
		err := ot.cmd.RunOpen(ctx, "github.com/user/project", command.SessionModeDetach)
		require.NoError(t, err)
	})

	t.Run("does not touch tmux with none", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.expectWorktrees(ctx)

		err := ot.cmd.RunOpen(ctx, "github.com/user/project", command.SessionModeNone)
		require.NoError(t, err)
		assert.Contains(t, ot.log.String(), ot.dir("main"))
	})

	queries := []struct {
		name  string
		query string
	}{
		{name: "by the end of its name", query: "user/project"},
		{name: "by the project", query: "project"},
		{name: "by the name with slashes around", query: "/github.com/user/project/"},
		{name: "by a URL", query: "https://github.com/user/project.git"},
		{name: "by an scp-like URL", query: "git@github.com:user/project.git"},
	}
	for _, tt := range queries {
		t.Run("finds the repository "+tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ot := newOpenTest(t)

			ot.expectWorktrees(ctx)

			err := ot.cmd.RunOpen(ctx, tt.query, command.SessionModeNone)
			require.NoError(t, err)
		})
	}
}

func TestRunOpenErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		query   string
		wantErr string
	}{
		{name: "ambiguous name", query: "tool", wantErr: "github.com/other/tool, github.com/user/tool"},
		{name: "missing project", query: "missing", wantErr: "repository not found"},
		{name: "missing user/project", query: "user/missing", wantErr: "repository not found"},
		{name: "missing URL", query: "https://github.com/user/missing", wantErr: "repository not found"},
		{name: "partial name", query: "roject", wantErr: "repository not found"},
		{name: "invalid URL", query: "https://github.com/project", wantErr: "cannot parse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ot := newOpenTest(t)

			ot.config.EXPECT().RootDir(ctx).Return(ot.rootDir, nil)

			// No git or tmux calls are expected.
			err := ot.cmd.RunOpen(ctx, tt.query, command.SessionModeAttach)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}

	t.Run("RootDir fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		err := ot.cmd.RunOpen(ctx, "project", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("Worktrees fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.config.EXPECT().RootDir(ctx).Return(ot.rootDir, nil)
		ot.git.EXPECT().Worktrees(ctx, ot.bareDir).Return(nil, assert.AnError)

		err := ot.cmd.RunOpen(ctx, "project", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("no worktrees", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.config.EXPECT().RootDir(ctx).Return(ot.rootDir, nil)
		ot.git.EXPECT().Worktrees(ctx, ot.bareDir).Return([]git.Worktree{}, nil)

		err := ot.cmd.RunOpen(ctx, "project", command.SessionModeAttach)
		require.ErrorContains(t, err, "no worktrees")
	})

	t.Run("HeadBranch fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ot := newOpenTest(t)

		ot.config.EXPECT().RootDir(ctx).Return(ot.rootDir, nil)
		ot.git.EXPECT().Worktrees(ctx, ot.bareDir).Return([]git.Worktree{{Dir: ot.dir("main"), Branch: "main"}}, nil)
		ot.git.EXPECT().HeadBranch(ctx, ot.bareDir).Return("", assert.AnError)

		err := ot.cmd.RunOpen(ctx, "project", command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	tmuxErrors := []struct {
		name   string
		expect func(ctx context.Context, ot *openTest)
	}{
		{
			name: "HasSession fails",
			expect: func(ctx context.Context, ot *openTest) {
				ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(false, assert.AnError)
			},
		},
		{
			name: "NewSession fails",
			expect: func(ctx context.Context, ot *openTest) {
				ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(false, nil)
				ot.tmux.EXPECT().NewSession(ctx, openTestSession, "main", gomock.Any()).Return(assert.AnError)
			},
		},
		{
			name: "Windows fails",
			expect: func(ctx context.Context, ot *openTest) {
				ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(true, nil)
				ot.tmux.EXPECT().Windows(ctx, openTestSession).Return(nil, assert.AnError)
			},
		},
		{
			name: "NewWindow fails",
			expect: func(ctx context.Context, ot *openTest) {
				ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(false, nil)
				ot.tmux.EXPECT().NewSession(ctx, openTestSession, "main", gomock.Any()).Return(nil)
				ot.tmux.EXPECT().NewWindow(ctx, openTestSession, "detached", gomock.Any()).Return(tmux.WindowID(""), assert.AnError)
			},
		},
		{
			name: "AttachSession fails",
			expect: func(ctx context.Context, ot *openTest) {
				ot.tmux.EXPECT().HasSession(ctx, openTestSession).Return(true, nil)
				ot.tmux.EXPECT().Windows(ctx, openTestSession).Return([]tmux.Window{
					{ID: "@1", Name: "main"},
					{ID: "@2", Name: "detached"},
					{ID: "@3", Name: "feature/foo"},
				}, nil)
				ot.tmux.EXPECT().AttachSession(ctx, openTestSession).Return(assert.AnError)
			},
		},
	}
	for _, tt := range tmuxErrors {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ot := newOpenTest(t)

			ot.expectWorktrees(ctx)
			ot.tmux.EXPECT().SanitizeSessionName("github.com/user/project").Return(openTestSession)
			tt.expect(ctx, ot)

			err := ot.cmd.RunOpen(ctx, "project", command.SessionModeAttach)
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
