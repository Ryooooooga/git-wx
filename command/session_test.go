package command_test

import (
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
