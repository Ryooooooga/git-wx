package command_test

import (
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
)

// completeTest sets up a root directory with repositories, one of which, github.com/user/project,
// has worktrees of main and feature/foo, and changes the current directory to the worktree of main.
// As the completer reads the current directory, tests that use it cannot run in parallel.
type completeTest struct {
	completer  *command.Completer
	config     *mockconfig.MockConfig
	git        *mockgit.MockGit
	rootDir    string
	projectDir string
	bareDir    string
}

func newCompleteTest(t *testing.T) *completeTest {
	t.Helper()

	ctrl := gomock.NewController(t)
	cfg := mockconfig.NewMockConfig(ctrl)
	g := mockgit.NewMockGit(ctrl)

	rootDir := t.TempDir()
	resolvedRootDir, err := filepath.EvalSymlinks(rootDir)
	require.NoError(t, err)

	for _, dir := range []string{
		"github.com/user/project/project.git",
		"github.com/user/project/main",
		"github.com/user/project/feature/foo",
		"github.com/user/tool/tool.git",
		"github.com/other/tool/tool.git",
		"example.com/user/project-2/project-2.git",
		"example.com/other/project/project.git",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(rootDir, dir), 0o755))
	}
	projectDir := filepath.Join(resolvedRootDir, "github.com", "user", "project")

	t.Chdir(filepath.Join(rootDir, "github.com", "user", "project", "main"))

	return &completeTest{
		completer:  command.NewCompleter(cfg, g),
		config:     cfg,
		git:        g,
		rootDir:    rootDir,
		projectDir: projectDir,
		bareDir:    filepath.Join(projectDir, "project.git"),
	}
}

func (ct *completeTest) worktrees() []git.Worktree {
	return []git.Worktree{
		{Dir: filepath.Join(ct.projectDir, "main"), Branch: "main"},
		{Dir: filepath.Join(ct.projectDir, "feature", "foo"), Branch: "feature/foo"},
		// Not under the project directory.
		{Dir: os.TempDir(), Branch: "elsewhere"},
	}
}

func TestCompleteRepositories(t *testing.T) {
	tests := []struct {
		name  string
		typed string
		want  []string
	}{
		{
			// github.com/user/project and example.com/other/project share project, and tool is
			// shared as well.
			name:  "the shortest ends",
			typed: "",
			want:  []string{"other/project", "other/tool", "project-2", "user/project", "user/tool"},
		},
		{
			name:  "the longer ends after a slash",
			typed: "user/",
			want: []string{
				"example.com/other/project",
				"example.com/user/project-2",
				"github.com/other/tool",
				"github.com/user/project",
				"github.com/user/tool",
				"other/project",
				"other/tool",
				"project-2",
				"user/project",
				"user/project-2",
				"user/tool",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			ct := newCompleteTest(t)

			ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)

			got, err := ct.completer.CompleteRepositories(ctx, tt.typed)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("RootDir fails", func(t *testing.T) {
		ctx := t.Context()
		ct := newCompleteTest(t)

		ct.config.EXPECT().RootDir(ctx).Return("", assert.AnError)

		_, err := ct.completer.CompleteRepositories(ctx, "")
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestCompleteWorktrees(t *testing.T) {
	t.Run("the worktrees under the project directory", func(t *testing.T) {
		ctx := t.Context()
		ct := newCompleteTest(t)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		ct.git.EXPECT().Worktrees(ctx, ct.bareDir).Return(ct.worktrees(), nil)

		got, err := ct.completer.CompleteWorktrees(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"feature/foo", "main"}, got)
	})

	t.Run("outside a repository", func(t *testing.T) {
		ctx := t.Context()
		ct := newCompleteTest(t)
		t.Chdir(ct.rootDir)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)

		// No git calls are expected.
		_, err := ct.completer.CompleteWorktrees(ctx)
		require.Error(t, err)
	})

	t.Run("Worktrees fails", func(t *testing.T) {
		ctx := t.Context()
		ct := newCompleteTest(t)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		ct.git.EXPECT().Worktrees(ctx, ct.bareDir).Return(nil, assert.AnError)

		_, err := ct.completer.CompleteWorktrees(ctx)
		require.ErrorIs(t, err, assert.AnError)
	})
}

func TestCompleteBranches(t *testing.T) {
	t.Run("the local and remote branches without worktrees", func(t *testing.T) {
		ctx := t.Context()
		ct := newCompleteTest(t)

		ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
		ct.git.EXPECT().LocalBranches(ctx, ct.bareDir).Return([]string{"main", "feature/foo", "old", "both"}, nil)
		ct.git.EXPECT().RemoteBranches(ctx, ct.bareDir, "origin").Return([]string{"main", "both", "remote-only"}, nil)
		ct.git.EXPECT().Worktrees(ctx, ct.bareDir).Return(ct.worktrees(), nil)

		got, err := ct.completer.CompleteBranches(ctx)
		require.NoError(t, err)
		assert.Equal(t, []string{"both", "old", "remote-only"}, got)
	})

	errors := []struct {
		name   string
		expect func(ct *completeTest)
	}{
		{
			name: "LocalBranches fails",
			expect: func(ct *completeTest) {
				ct.git.EXPECT().LocalBranches(gomock.Any(), ct.bareDir).Return(nil, assert.AnError)
			},
		},
		{
			name: "RemoteBranches fails",
			expect: func(ct *completeTest) {
				ct.git.EXPECT().LocalBranches(gomock.Any(), ct.bareDir).Return([]string{}, nil)
				ct.git.EXPECT().RemoteBranches(gomock.Any(), ct.bareDir, "origin").Return(nil, assert.AnError)
			},
		},
		{
			name: "Worktrees fails",
			expect: func(ct *completeTest) {
				ct.git.EXPECT().LocalBranches(gomock.Any(), ct.bareDir).Return([]string{}, nil)
				ct.git.EXPECT().RemoteBranches(gomock.Any(), ct.bareDir, "origin").Return([]string{}, nil)
				ct.git.EXPECT().Worktrees(gomock.Any(), ct.bareDir).Return(nil, assert.AnError)
			},
		},
	}
	for _, tt := range errors {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			ct := newCompleteTest(t)

			ct.config.EXPECT().RootDir(ctx).Return(ct.rootDir, nil)
			tt.expect(ct)

			_, err := ct.completer.CompleteBranches(ctx)
			require.ErrorIs(t, err, assert.AnError)
		})
	}
}
