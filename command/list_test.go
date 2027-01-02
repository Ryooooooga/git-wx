package command_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/command"
	mockconfig "github.com/Ryooooooga/git-wx/config/mock"
	"github.com/Ryooooooga/git-wx/tmux"
	mocktmux "github.com/Ryooooooga/git-wx/tmux/mock"
)

type listTest struct {
	cmd     *command.ListCommand
	config  *mockconfig.MockConfig
	tmux    *mocktmux.MockTmux
	log     *bytes.Buffer
	rootDir string
}

func newListTest(t *testing.T, out *bytes.Buffer) *listTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	tm := mocktmux.NewMockTmux(ctrl)
	var log bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&log, nil))

	// Session names are sanitized as tmux does.
	tm.EXPECT().SanitizeSessionName(gomock.Any()).DoAndReturn(func(name string) tmux.SessionName {
		return tmux.SessionName(strings.ReplaceAll(name, ".", "_"))
	}).AnyTimes()

	rootDir := t.TempDir()
	for _, dir := range []string{
		"github.com/user/project/.bare",
		"github.com/user/project/main",
		"github.com/other/tool/.bare",
		"example.com/user/project/.bare",
		"github.com/user/not-a-repository/main",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, dir), 0o755))
	}

	return &listTest{
		cmd:     command.NewListCommand(logger, cfg, tm, out),
		config:  cfg,
		tmux:    tm,
		log:     &log,
		rootDir: rootDir,
	}
}

func TestRunList(t *testing.T) {
	t.Parallel()

	t.Run("prints the names with the marks of the open sessions", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		lt := newListTest(t, &out)

		lt.config.EXPECT().RootDir(ctx).Return(lt.rootDir, nil)
		lt.tmux.EXPECT().Sessions(ctx).Return([]tmux.SessionName{"github_com/user/project", "unrelated"}, nil)

		require.NoError(t, lt.cmd.RunList(ctx, false))
		assert.Equal(t, "  example.com/user/project\n  github.com/other/tool\n* github.com/user/project\n", out.String())
	})

	t.Run("prints the full paths", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		lt := newListTest(t, &out)

		lt.config.EXPECT().RootDir(ctx).Return(lt.rootDir, nil)
		lt.tmux.EXPECT().Sessions(ctx).Return([]tmux.SessionName{"example_com/user/project"}, nil)

		require.NoError(t, lt.cmd.RunList(ctx, true))
		assert.Equal(t,
			"* "+filepath.Join(lt.rootDir, "example.com/user/project")+"\n"+
				"  "+filepath.Join(lt.rootDir, "github.com/other/tool")+"\n"+
				"  "+filepath.Join(lt.rootDir, "github.com/user/project")+"\n",
			out.String(),
		)
	})

	t.Run("warns and prints without marks if the sessions cannot be listed", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		lt := newListTest(t, &out)

		lt.config.EXPECT().RootDir(ctx).Return(lt.rootDir, nil)
		lt.tmux.EXPECT().Sessions(ctx).Return(nil, assert.AnError)

		require.NoError(t, lt.cmd.RunList(ctx, false))
		assert.Equal(t, "  example.com/user/project\n  github.com/other/tool\n  github.com/user/project\n", out.String())
		assert.Contains(t, lt.log.String(), "level=WARN")
	})

	t.Run("prints nothing without repositories", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		var out bytes.Buffer
		lt := newListTest(t, &out)

		lt.config.EXPECT().RootDir(ctx).Return(filepath.Join(t.TempDir(), "missing"), nil)
		lt.tmux.EXPECT().Sessions(ctx).Return([]tmux.SessionName{}, nil).AnyTimes()

		require.NoError(t, lt.cmd.RunList(ctx, false))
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
		lt := newListTest(t, &bytes.Buffer{})

		lt.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		require.ErrorIs(t, lt.cmd.RunList(ctx, false), assert.AnError)
	})

	t.Run("writing fails", func(t *testing.T) {
		t.Parallel()

		ctx := t.Context()
		lt := newListTest(t, &bytes.Buffer{})
		cmd := command.NewListCommand(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), lt.config, lt.tmux, failingWriter{})

		lt.config.EXPECT().RootDir(ctx).Return(lt.rootDir, nil)
		lt.tmux.EXPECT().Sessions(ctx).Return([]tmux.SessionName{}, nil)

		require.ErrorContains(t, cmd.RunList(ctx, false), "write failed")
	})
}
