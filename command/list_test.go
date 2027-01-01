package command_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/command"
	mockconfig "github.com/Ryooooooga/git-wx/config/mock"
)

func newListTest(t *testing.T, out *bytes.Buffer) (*command.ListCommand, *mockconfig.MockConfig, string) {
	t.Helper()

	cfg := mockconfig.NewMockConfig(gomock.NewController(t))
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))

	rootDir := t.TempDir()
	for _, dir := range []string{
		"github.com/user/project/project.git",
		"github.com/user/project/main",
		"github.com/other/tool/tool.git",
		"example.com/user/project/project.git",
		"github.com/user/not-a-repository/main",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, dir), 0o755))
	}

	return command.NewListCommand(logger, cfg, out), cfg, rootDir
}

func TestRunList(t *testing.T) {
	t.Parallel()

	t.Run("prints the names", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		cmd, cfg, rootDir := newListTest(t, &out)

		cfg.EXPECT().RootDir(ctx).Return(rootDir, nil)

		require.NoError(t, cmd.RunList(ctx, false))
		assert.Equal(t, "example.com/user/project\ngithub.com/other/tool\ngithub.com/user/project\n", out.String())
	})

	t.Run("prints the full paths", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		cmd, cfg, rootDir := newListTest(t, &out)

		cfg.EXPECT().RootDir(ctx).Return(rootDir, nil)

		require.NoError(t, cmd.RunList(ctx, true))
		assert.Equal(t,
			filepath.Join(rootDir, "example.com/user/project")+"\n"+
				filepath.Join(rootDir, "github.com/other/tool")+"\n"+
				filepath.Join(rootDir, "github.com/user/project")+"\n",
			out.String(),
		)
	})

	t.Run("prints nothing without repositories", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		cmd, cfg, _ := newListTest(t, &out)

		cfg.EXPECT().RootDir(ctx).Return(filepath.Join(t.TempDir(), "missing"), nil)

		require.NoError(t, cmd.RunList(ctx, false))
		assert.Empty(t, out.String())
	})
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestRunListErrors(t *testing.T) {
	t.Parallel()

	t.Run("RootDir fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		cmd, cfg, _ := newListTest(t, &bytes.Buffer{})

		cfg.EXPECT().RootDir(ctx).Return("", assert.AnError)

		require.ErrorIs(t, cmd.RunList(ctx, false), assert.AnError)
	})

	t.Run("writing fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		cfg := mockconfig.NewMockConfig(gomock.NewController(t))
		_, _, rootDir := newListTest(t, &bytes.Buffer{})
		cmd := command.NewListCommand(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), cfg, failingWriter{})

		cfg.EXPECT().RootDir(ctx).Return(rootDir, nil)

		require.ErrorContains(t, cmd.RunList(ctx, false), "write failed")
	})
}
