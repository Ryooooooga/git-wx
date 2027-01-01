package command_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
	mocktmux "github.com/Ryooooooga/git-wx/tmux/mock"
)

func TestParseSessionMode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  command.SessionMode
	}{
		{input: "attach", want: command.SessionModeAttach},
		{input: "detach", want: command.SessionModeDetach},
		{input: "none", want: command.SessionModeNone},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			got, err := command.ParseSessionMode(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseSessionModeInvalid(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"", "Attach", "unknown"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			got, err := command.ParseSessionMode(input)
			require.ErrorIs(t, err, command.ErrInvalidSessionMode)
			assert.Zero(t, got)
		})
	}
}

const (
	testBranch      string           = "main"
	testSession     tmux.SessionName = "github_com/user/project"
	testWorktreeDir string           = "/root/github.com/user/project/main"
)

func newTestRepository(t *testing.T) *repositories.Repository {
	t.Helper()

	repo, err := repositories.Parse("/root", "user/project", func() (string, error) {
		t.Fatal("defaultUser must not be called")
		return "", nil
	})
	require.NoError(t, err)

	return repo
}

func TestOpenSession(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mode   command.SessionMode
		exists bool
		create bool
		attach bool
	}{
		{name: "attach to new session", mode: command.SessionModeAttach, exists: false, create: true, attach: true},
		{name: "attach to existing session", mode: command.SessionModeAttach, exists: true, create: false, attach: true},
		{name: "detach with new session", mode: command.SessionModeDetach, exists: false, create: true, attach: false},
		{name: "detach with existing session", mode: command.SessionModeDetach, exists: true, create: false, attach: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ctrl := gomock.NewController(t)
			mockTmux := mocktmux.NewMockTmux(ctrl)

			mockTmux.EXPECT().
				SanitizeSessionName("github.com/user/project").
				Return(testSession)
			mockTmux.EXPECT().
				HasSession(ctx, testSession).
				Return(tt.exists, nil)
			if tt.create {
				mockTmux.EXPECT().
					NewSession(ctx, testSession, testBranch, testWorktreeDir).
					Return(nil)
			}
			if tt.attach {
				mockTmux.EXPECT().
					AttachSession(ctx, testSession).
					Return(nil)
			}

			err := command.OpenSession(ctx, mockTmux, newTestRepository(t), testBranch, tt.mode)
			require.NoError(t, err)
		})
	}
}

func TestOpenSessionNone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	ctrl := gomock.NewController(t)
	mockTmux := mocktmux.NewMockTmux(ctrl)

	// No calls to tmux are expected.
	err := command.OpenSession(ctx, mockTmux, newTestRepository(t), testBranch, command.SessionModeNone)
	require.NoError(t, err)
}

func TestOpenSessionErrors(t *testing.T) {
	t.Parallel()

	t.Run("HasSession fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		mockTmux := mocktmux.NewMockTmux(ctrl)

		mockTmux.EXPECT().
			SanitizeSessionName("github.com/user/project").
			Return(testSession)
		mockTmux.EXPECT().
			HasSession(ctx, testSession).
			Return(false, assert.AnError)

		err := command.OpenSession(ctx, mockTmux, newTestRepository(t), testBranch, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("NewSession fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		mockTmux := mocktmux.NewMockTmux(ctrl)

		mockTmux.EXPECT().
			SanitizeSessionName("github.com/user/project").
			Return(testSession)
		mockTmux.EXPECT().
			HasSession(ctx, testSession).
			Return(false, nil)
		mockTmux.EXPECT().
			NewSession(ctx, testSession, testBranch, testWorktreeDir).
			Return(assert.AnError)

		err := command.OpenSession(ctx, mockTmux, newTestRepository(t), testBranch, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("AttachSession fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		mockTmux := mocktmux.NewMockTmux(ctrl)

		mockTmux.EXPECT().
			SanitizeSessionName("github.com/user/project").
			Return(testSession)
		mockTmux.EXPECT().
			HasSession(ctx, testSession).
			Return(true, nil)
		mockTmux.EXPECT().
			AttachSession(ctx, testSession).
			Return(assert.AnError)

		err := command.OpenSession(ctx, mockTmux, newTestRepository(t), testBranch, command.SessionModeAttach)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestOpenWindow(t *testing.T) {
	t.Parallel()

	const window tmux.WindowID = "@3"

	tests := []struct {
		name   string
		mode   command.SessionMode
		exists bool
	}{
		{name: "attach to a new session", mode: command.SessionModeAttach, exists: false},
		{name: "attach to a new window in the existing session", mode: command.SessionModeAttach, exists: true},
		{name: "detach with a new session", mode: command.SessionModeDetach, exists: false},
		{name: "detach with a new window in the existing session", mode: command.SessionModeDetach, exists: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ctrl := gomock.NewController(t)
			tm := mocktmux.NewMockTmux(ctrl)
			attach := tt.mode == command.SessionModeAttach

			calls := []any{
				tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession),
				tm.EXPECT().HasSession(ctx, testSession).Return(tt.exists, nil),
			}
			if tt.exists {
				calls = append(calls, tm.EXPECT().NewWindow(ctx, testSession, testBranch, testWorktreeDir).Return(window, nil))
				if attach {
					// The new window must be shown when attaching.
					calls = append(calls, tm.EXPECT().SelectWindow(ctx, window).Return(nil))
				}
			} else {
				calls = append(calls, tm.EXPECT().NewSession(ctx, testSession, testBranch, testWorktreeDir).Return(nil))
			}
			if attach {
				calls = append(calls, tm.EXPECT().AttachSession(ctx, testSession).Return(nil))
			}
			gomock.InOrder(calls...)

			err := command.OpenWindow(ctx, tm, newTestRepository(t), testBranch, tt.mode)
			require.NoError(t, err)
		})
	}
}

func TestOpenWindowNone(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	ctrl := gomock.NewController(t)
	tm := mocktmux.NewMockTmux(ctrl)

	// No calls to tmux are expected.
	err := command.OpenWindow(ctx, tm, newTestRepository(t), testBranch, command.SessionModeNone)
	require.NoError(t, err)
}

func TestOpenWindowErrors(t *testing.T) {
	t.Parallel()

	const window tmux.WindowID = "@3"

	tests := []struct {
		name   string
		expect func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder)
	}{
		{
			name: "HasSession fails",
			expect: func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder) {
				tm.HasSession(ctx, testSession).Return(false, assert.AnError)
			},
		},
		{
			name: "NewSession fails",
			expect: func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder) {
				tm.HasSession(ctx, testSession).Return(false, nil)
				tm.NewSession(ctx, testSession, testBranch, testWorktreeDir).Return(assert.AnError)
			},
		},
		{
			name: "NewWindow fails",
			expect: func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder) {
				tm.HasSession(ctx, testSession).Return(true, nil)
				tm.NewWindow(ctx, testSession, testBranch, testWorktreeDir).Return(tmux.WindowID(""), assert.AnError)
			},
		},
		{
			name: "SelectWindow fails",
			expect: func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder) {
				tm.HasSession(ctx, testSession).Return(true, nil)
				tm.NewWindow(ctx, testSession, testBranch, testWorktreeDir).Return(window, nil)
				tm.SelectWindow(ctx, window).Return(assert.AnError)
			},
		},
		{
			name: "AttachSession fails",
			expect: func(ctx context.Context, tm *mocktmux.MockTmuxMockRecorder) {
				tm.HasSession(ctx, testSession).Return(false, nil)
				tm.NewSession(ctx, testSession, testBranch, testWorktreeDir).Return(nil)
				tm.AttachSession(ctx, testSession).Return(assert.AnError)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			ctrl := gomock.NewController(t)
			tm := mocktmux.NewMockTmux(ctrl)

			tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession)
			tt.expect(ctx, tm.EXPECT())

			err := command.OpenWindow(ctx, tm, newTestRepository(t), testBranch, command.SessionModeAttach)
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}

func TestCloseWindows(t *testing.T) {
	t.Parallel()

	t.Run("closes the windows named after the branch", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		tm := mocktmux.NewMockTmux(ctrl)

		gomock.InOrder(
			tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession),
			tm.EXPECT().HasSession(ctx, testSession).Return(true, nil),
			tm.EXPECT().Windows(ctx, testSession).Return([]tmux.Window{
				{ID: "@1", Name: "main"},
				{ID: "@2", Name: "feature/foo"},
				{ID: "@3", Name: "feature"},
				{ID: "@4", Name: "feature/foo"},
			}, nil),
			tm.EXPECT().KillWindow(ctx, tmux.WindowID("@2")).Return(nil),
			tm.EXPECT().KillWindow(ctx, tmux.WindowID("@4")).Return(nil),
		)

		err := command.CloseWindows(ctx, tm, newTestRepository(t), "feature/foo")
		require.NoError(t, err)
	})

	t.Run("does nothing without the session", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		tm := mocktmux.NewMockTmux(ctrl)

		gomock.InOrder(
			tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession),
			tm.EXPECT().HasSession(ctx, testSession).Return(false, nil),
		)

		err := command.CloseWindows(ctx, tm, newTestRepository(t), testBranch)
		require.NoError(t, err)
	})
}

func TestCloseWindowsErrors(t *testing.T) {
	t.Parallel()

	t.Run("HasSession fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		tm := mocktmux.NewMockTmux(ctrl)

		tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession)
		tm.EXPECT().HasSession(ctx, testSession).Return(false, assert.AnError)

		err := command.CloseWindows(ctx, tm, newTestRepository(t), testBranch)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("Windows fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		tm := mocktmux.NewMockTmux(ctrl)

		tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession)
		tm.EXPECT().HasSession(ctx, testSession).Return(true, nil)
		tm.EXPECT().Windows(ctx, testSession).Return(nil, assert.AnError)

		err := command.CloseWindows(ctx, tm, newTestRepository(t), testBranch)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("KillWindow fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		ctrl := gomock.NewController(t)
		tm := mocktmux.NewMockTmux(ctrl)

		tm.EXPECT().SanitizeSessionName("github.com/user/project").Return(testSession)
		tm.EXPECT().HasSession(ctx, testSession).Return(true, nil)
		tm.EXPECT().Windows(ctx, testSession).Return([]tmux.Window{{ID: "@1", Name: testBranch}}, nil)
		tm.EXPECT().KillWindow(ctx, tmux.WindowID("@1")).Return(assert.AnError)

		err := command.CloseWindows(ctx, tm, newTestRepository(t), testBranch)
		require.ErrorIs(t, err, assert.AnError)
	})
}
