package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	mockgit "github.com/Ryooooooga/git-wx/git/mock"
	mockgithub "github.com/Ryooooooga/git-wx/github/mock"
)

func newTestConfig(t *testing.T) (*config.RealConfig, *mockgit.MockGit, *mockgithub.MockGitHub) {
	t.Helper()

	ctrl := gomock.NewController(t)
	mockGit := mockgit.NewMockGit(ctrl)
	mockGitHub := mockgithub.NewMockGitHub(ctrl)

	return config.NewConfig(mockGit, mockGitHub), mockGit, mockGitHub
}

func TestRootDir(t *testing.T) {
	t.Parallel()

	relative, err := filepath.Abs("relative/dir")
	require.NoError(t, err)

	tests := []struct {
		name       string
		configured string
		want       string
	}{
		{
			name:       "absolute path",
			configured: "/path/to/root",
			want:       "/path/to/root",
		},
		{
			name:       "relative path",
			configured: "relative/dir",
			want:       relative,
		},
		{
			name:       "unclean path",
			configured: "/path/to/../root/",
			want:       "/path/root",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			c, mockGit, _ := newTestConfig(t)

			mockGit.EXPECT().
				GlobalConfig(ctx, git.ConfigKey("wx.root"), git.ConfigTypePath).
				Return(tt.configured, nil)

			got, err := c.RootDir(ctx)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRootDirDefault(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	ctx := t.Context()
	c, mockGit, _ := newTestConfig(t)

	mockGit.EXPECT().
		GlobalConfig(ctx, git.ConfigKey("wx.root"), git.ConfigTypePath).
		Return("", nil)

	got, err := c.RootDir(ctx)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "dev"), got)
}

func TestRootDirGitError(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	c, mockGit, _ := newTestConfig(t)

	mockGit.EXPECT().
		GlobalConfig(ctx, git.ConfigKey("wx.root"), git.ConfigTypePath).
		Return("", assert.AnError)

	_, err := c.RootDir(ctx)
	require.ErrorIs(t, err, assert.AnError)
}

func TestUser(t *testing.T) {
	t.Parallel()

	t.Run("from git config", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, _ := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKey("wx.user"), git.ConfigTypeString).
			Return("alice", nil)

		got, err := c.User(ctx)
		require.NoError(t, err)
		assert.Equal(t, "alice", got)
	})

	t.Run("falls back to GitHub", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, mockGitHub := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKey("wx.user"), git.ConfigTypeString).
			Return("", nil)
		mockGitHub.EXPECT().
			UserLogin(ctx).
			Return("bob", nil)

		got, err := c.User(ctx)
		require.NoError(t, err)
		assert.Equal(t, "bob", got)
	})

	t.Run("git error", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, _ := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKey("wx.user"), git.ConfigTypeString).
			Return("", assert.AnError)

		_, err := c.User(ctx)
		require.ErrorIs(t, err, assert.AnError)
	})

	t.Run("GitHub error", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, mockGitHub := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKey("wx.user"), git.ConfigTypeString).
			Return("", nil)
		mockGitHub.EXPECT().
			UserLogin(ctx).
			Return("", assert.AnError)

		_, err := c.User(ctx)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestDefaultBranch(t *testing.T) {
	t.Parallel()

	t.Run("from git config", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, _ := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKeyInitDefaultBranch, git.ConfigTypeString).
			Return("trunk", nil)

		got, err := c.DefaultBranch(ctx)
		require.NoError(t, err)
		assert.Equal(t, "trunk", got)
	})

	t.Run("defaults to main", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, _ := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKeyInitDefaultBranch, git.ConfigTypeString).
			Return("", nil)

		got, err := c.DefaultBranch(ctx)
		require.NoError(t, err)
		assert.Equal(t, "main", got)
	})

	t.Run("git error", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		c, mockGit, _ := newTestConfig(t)

		mockGit.EXPECT().
			GlobalConfig(ctx, git.ConfigKeyInitDefaultBranch, git.ConfigTypeString).
			Return("", assert.AnError)

		_, err := c.DefaultBranch(ctx)
		require.ErrorIs(t, err, assert.AnError)
	})
}
