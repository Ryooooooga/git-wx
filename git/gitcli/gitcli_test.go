package gitcli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/git/gitcli"
	"github.com/Ryooooooga/git-wx/utils/execx"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

// setupGit isolates git from the user's and the system's config, and returns the temporary home
// directory. As it sets environment variables, tests that use it cannot run in parallel.
func setupGit(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")

	return home
}

// gitOutput runs git for the test and returns its trimmed output.
func gitOutput(t *testing.T, args ...string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)

	return strings.TrimSpace(string(out))
}

func writeGlobalConfig(t *testing.T, home string, content string) {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(content), 0o600))
}

// initBareWithCommit creates a bare repository whose branch trunk has one commit.
func initBareWithCommit(t *testing.T, home string) string {
	t.Helper()

	const branch = "trunk"

	ctx := t.Context()
	g := gitcli.New()

	bareDir := filepath.Join(home, "src", "src.git")
	worktreeDir := filepath.Join(home, "src", branch)

	require.NoError(t, g.Init(ctx, bareDir, git.InitOpt{DefaultBranch: opt.Some(branch), Bare: true}))
	require.NoError(t, g.AddWorktree(ctx, bareDir, branch, worktreeDir, git.AddWorktreeOpt{Orphan: true, NoCheckout: false}))
	gitOutput(t, "-C", worktreeDir, "commit", "--allow-empty", "-m", "initial")

	return bareDir
}

func TestGlobalConfig(t *testing.T) {
	home := setupGit(t)
	writeGlobalConfig(t, home, `
[wx]
	user = alice
	root = ~/src
	spaced = "  a b  "
[init]
	defaultBranch = trunk
`)

	tests := []struct {
		name string
		key  git.ConfigKey
		typ  git.ConfigType
		want string
	}{
		{name: "string", key: "wx.user", typ: git.ConfigTypeString, want: "alice"},
		{name: "string with spaces", key: "wx.spaced", typ: git.ConfigTypeString, want: "  a b  "},
		{name: "known key", key: git.ConfigKeyInitDefaultBranch, typ: git.ConfigTypeString, want: "trunk"},
		{name: "path expands ~", key: "wx.root", typ: git.ConfigTypePath, want: filepath.Join(home, "src")},
		{name: "unset string", key: "wx.missing", typ: git.ConfigTypeString, want: ""},
		{name: "unset path", key: "wx.missing", typ: git.ConfigTypePath, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := gitcli.New().GlobalConfig(t.Context(), tt.key, tt.typ)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGlobalConfigIgnoresLocalConfig(t *testing.T) {
	home := setupGit(t)

	repo := filepath.Join(home, "repo")
	gitOutput(t, "init", "--quiet", repo)
	gitOutput(t, "-C", repo, "config", "--local", "wx.user", "local")
	t.Chdir(repo)

	got, err := gitcli.New().GlobalConfig(t.Context(), "wx.user", git.ConfigTypeString)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestGlobalConfigError(t *testing.T) {
	home := setupGit(t)
	writeGlobalConfig(t, home, "[wx\n")

	_, err := gitcli.New().GlobalConfig(t.Context(), "wx.user", git.ConfigTypeString)

	var execErr *execx.Error
	require.ErrorAs(t, err, &execErr)
	assert.NotEmpty(t, execErr.Stderr)
}

func TestInit(t *testing.T) {
	t.Run("bare with the default branch", func(t *testing.T) {
		home := setupGit(t)
		dir := filepath.Join(home, "a", "project.git")

		err := gitcli.New().Init(t.Context(), dir, git.InitOpt{DefaultBranch: opt.Some("trunk"), Bare: true})
		require.NoError(t, err)

		assert.Equal(t, "true", gitOutput(t, "--git-dir="+dir, "rev-parse", "--is-bare-repository"))
		assert.Equal(t, "refs/heads/trunk", gitOutput(t, "--git-dir="+dir, "symbolic-ref", "HEAD"))
	})

	t.Run("non-bare with git's default branch", func(t *testing.T) {
		home := setupGit(t)
		writeGlobalConfig(t, home, "[init]\n\tdefaultBranch = develop\n")
		dir := filepath.Join(home, "project")

		err := gitcli.New().Init(t.Context(), dir, git.InitOpt{DefaultBranch: opt.None[string](), Bare: false})
		require.NoError(t, err)

		assert.DirExists(t, filepath.Join(dir, ".git"))
		assert.Equal(t, "refs/heads/develop", gitOutput(t, "-C", dir, "symbolic-ref", "HEAD"))
	})

	t.Run("fails on a file", func(t *testing.T) {
		home := setupGit(t)
		file := filepath.Join(home, "file")
		require.NoError(t, os.WriteFile(file, nil, 0o600))

		err := gitcli.New().Init(t.Context(), file, git.InitOpt{DefaultBranch: opt.None[string](), Bare: true})
		require.Error(t, err)
	})
}

func TestClone(t *testing.T) {
	t.Run("bare", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		dir := filepath.Join(home, "dst", "dst.git")

		err := gitcli.New().Clone(t.Context(), src, dir, git.CloneOpt{Bare: true})
		require.NoError(t, err)

		assert.Equal(t, "true", gitOutput(t, "--git-dir="+dir, "rev-parse", "--is-bare-repository"))
		assert.Equal(t, "initial", gitOutput(t, "--git-dir="+dir, "log", "-1", "--format=%s", "trunk"))
	})

	t.Run("non-bare", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		dir := filepath.Join(home, "dst")

		err := gitcli.New().Clone(t.Context(), src, dir, git.CloneOpt{Bare: false})
		require.NoError(t, err)

		assert.Equal(t, "trunk", gitOutput(t, "-C", dir, "branch", "--show-current"))
	})

	t.Run("fails on a missing repository", func(t *testing.T) {
		home := setupGit(t)

		err := gitcli.New().Clone(t.Context(), filepath.Join(home, "missing.git"), filepath.Join(home, "dst"), git.CloneOpt{Bare: true})
		require.Error(t, err)

		_, ok := execx.ExitCode(err)
		assert.True(t, ok)
	})
}

func TestSetLocalConfig(t *testing.T) {
	home := setupGit(t)
	dir := filepath.Join(home, "project.git")
	g := gitcli.New()
	require.NoError(t, g.Init(t.Context(), dir, git.InitOpt{DefaultBranch: opt.None[string](), Bare: true}))

	key := git.ConfigKeyRemoteFetch(git.RemoteOrigin)
	value := git.ConfigValueFetchRefspec(git.RemoteOrigin)
	require.NoError(t, g.SetLocalConfig(t.Context(), dir, key, value))

	assert.Equal(t, "+refs/heads/*:refs/remotes/origin/*", gitOutput(t, "--git-dir="+dir, "config", "--local", string(key)))
	assert.NoFileExists(t, filepath.Join(home, ".gitconfig"), "the global config must not change")
}

func TestAddRemote(t *testing.T) {
	home := setupGit(t)
	dir := filepath.Join(home, "project.git")
	g := gitcli.New()
	require.NoError(t, g.Init(t.Context(), dir, git.InitOpt{DefaultBranch: opt.None[string](), Bare: true}))

	require.NoError(t, g.AddRemote(t.Context(), dir, git.RemoteOrigin, "https://github.com/user/project"))
	assert.Equal(t, "https://github.com/user/project", gitOutput(t, "--git-dir="+dir, "remote", "get-url", "origin"))

	err := g.AddRemote(t.Context(), dir, git.RemoteOrigin, "https://example.com/other")
	var execErr *execx.Error
	require.ErrorAs(t, err, &execErr)
	assert.Contains(t, execErr.Stderr, "already exists")
}

func TestRemoteURL(t *testing.T) {
	home := setupGit(t)
	dir := filepath.Join(home, "project.git")
	g := gitcli.New()
	require.NoError(t, g.Init(t.Context(), dir, git.InitOpt{DefaultBranch: opt.None[string](), Bare: true}))

	_, err := g.RemoteURL(t.Context(), dir, git.RemoteOrigin)
	require.Error(t, err)

	gitOutput(t, "--git-dir="+dir, "remote", "add", "origin", "git@github.com:user/project.git")
	url, err := g.RemoteURL(t.Context(), dir, git.RemoteOrigin)
	require.NoError(t, err)
	assert.Equal(t, "git@github.com:user/project.git", url)
}

func TestGitDir(t *testing.T) {
	home := setupGit(t)
	bareDir := initBareWithCommit(t, home)
	g := gitcli.New()

	dir, err := g.GitDir(t.Context(), filepath.Join(home, "src", "trunk"))
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(filepath.Join(bareDir, "worktrees", "trunk"))
	require.NoError(t, err)
	assert.Equal(t, want, dir)

	_, err = g.GitDir(t.Context(), filepath.Join(home, "missing"))
	require.Error(t, err)
}

func TestTopLevel(t *testing.T) {
	home := setupGit(t)
	initBareWithCommit(t, home)
	worktreeDir := filepath.Join(home, "src", "trunk")
	require.NoError(t, os.MkdirAll(filepath.Join(worktreeDir, "sub"), 0o755))
	g := gitcli.New()

	dir, err := g.TopLevel(t.Context(), filepath.Join(worktreeDir, "sub"))
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(worktreeDir)
	require.NoError(t, err)
	assert.Equal(t, want, dir)

	_, err = g.TopLevel(t.Context(), home)
	require.Error(t, err)
}

func TestAddWorktree(t *testing.T) {
	t.Run("orphan", func(t *testing.T) {
		home := setupGit(t)
		bareDir := filepath.Join(home, "project", "project.git")
		worktreeDir := filepath.Join(home, "project", "trunk")
		g := gitcli.New()
		require.NoError(t, g.Init(t.Context(), bareDir, git.InitOpt{DefaultBranch: opt.Some("trunk"), Bare: true}))

		err := g.AddWorktree(t.Context(), bareDir, "trunk", worktreeDir, git.AddWorktreeOpt{Orphan: true, NoCheckout: false})
		require.NoError(t, err)

		assert.Equal(t, "refs/heads/trunk", gitOutput(t, "-C", worktreeDir, "symbolic-ref", "HEAD"))
		assert.Equal(t, "false", gitOutput(t, "-C", worktreeDir, "rev-parse", "--is-bare-repository"))
	})

	t.Run("existing branch", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		gitOutput(t, "--git-dir="+bareDir, "branch", "feature/foo", "trunk")
		worktreeDir := filepath.Join(home, "src", "feature", "foo")

		err := gitcli.New().AddWorktree(t.Context(), bareDir, "feature/foo", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: false})
		require.NoError(t, err)

		assert.Equal(t, "feature/foo", gitOutput(t, "-C", worktreeDir, "branch", "--show-current"))
	})

	t.Run("existing branch without checkout", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		worktreeDir := filepath.Join(home, "src", "other")
		gitOutput(t, "-C", filepath.Join(home, "src", "trunk"), "commit", "--allow-empty", "-m", "second")
		gitOutput(t, "-C", filepath.Join(home, "src", "trunk"), "switch", "--quiet", "--detach")

		err := gitcli.New().AddWorktree(t.Context(), bareDir, "trunk", worktreeDir, git.AddWorktreeOpt{Orphan: false, NoCheckout: true})
		require.NoError(t, err)

		assert.Equal(t, "trunk", gitOutput(t, "-C", worktreeDir, "branch", "--show-current"))
		entries, err := os.ReadDir(worktreeDir)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, ".git", entries[0].Name())
	})

	t.Run("fails on a missing branch", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)

		err := gitcli.New().AddWorktree(t.Context(), bareDir, "missing", filepath.Join(home, "src", "missing"), git.AddWorktreeOpt{Orphan: false, NoCheckout: false})
		require.Error(t, err)
	})
}

// cloneBare makes a bare clone of src with the fetch refspec of origin set and fetched, as the
// clone command does.
func cloneBare(t *testing.T, home string, src string) string {
	t.Helper()

	dir := filepath.Join(home, "dst", "dst.git")
	gitOutput(t, "clone", "--quiet", "--bare", src, dir)
	gitOutput(t, "--git-dir="+dir, "config", "remote.origin.fetch", git.ConfigValueFetchRefspec(git.RemoteOrigin))

	return dir
}

func TestFetch(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	dir := cloneBare(t, home, src)
	gitOutput(t, "--git-dir="+src, "branch", "feature", "trunk")

	err := gitcli.New().Fetch(t.Context(), dir, git.RemoteOrigin)
	require.NoError(t, err)

	// Recent git also creates refs/remotes/origin/HEAD.
	refs := strings.Split(gitOutput(t, "--git-dir="+dir, "for-each-ref", "--format=%(refname)", "refs/remotes/"), "\n")
	assert.Subset(t, refs, []string{"refs/remotes/origin/feature", "refs/remotes/origin/trunk"})

	err = gitcli.New().Fetch(t.Context(), dir, "missing")
	require.Error(t, err)
}

func TestHeadBranch(t *testing.T) {
	t.Run("existing branch", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)

		got, err := gitcli.New().HeadBranch(t.Context(), src)
		require.NoError(t, err)
		assert.Equal(t, "trunk", got)
	})

	t.Run("unborn branch", func(t *testing.T) {
		home := setupGit(t)
		dir := filepath.Join(home, "project.git")
		gitOutput(t, "init", "--quiet", "--bare", "--initial-branch=feature/foo", dir)

		got, err := gitcli.New().HeadBranch(t.Context(), dir)
		require.NoError(t, err)
		assert.Equal(t, "feature/foo", got)
	})

	t.Run("fails on a detached HEAD", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		gitOutput(t, "--git-dir="+src, "update-ref", "--no-deref", "HEAD", "trunk")

		_, err := gitcli.New().HeadBranch(t.Context(), src)
		require.Error(t, err)
	})
}

func TestLocalBranches(t *testing.T) {
	t.Run("lists branches", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		gitOutput(t, "--git-dir="+src, "branch", "feature/foo", "trunk")
		gitOutput(t, "--git-dir="+src, "branch", "heads/x", "trunk")
		gitOutput(t, "--git-dir="+src, "tag", "feature/foo", "trunk")

		got, err := gitcli.New().LocalBranches(t.Context(), src)
		require.NoError(t, err)
		assert.Equal(t, []string{"feature/foo", "heads/x", "trunk"}, got)
	})

	t.Run("empty", func(t *testing.T) {
		home := setupGit(t)
		dir := filepath.Join(home, "project.git")
		gitOutput(t, "init", "--quiet", "--bare", dir)

		got, err := gitcli.New().LocalBranches(t.Context(), dir)
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestBranchExists(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	gitOutput(t, "--git-dir="+src, "tag", "v1", "trunk")
	g := gitcli.New()

	for branch, want := range map[string]bool{"trunk": true, "missing": false, "v1": false} {
		got, err := g.BranchExists(t.Context(), src, branch)
		require.NoError(t, err)
		assert.Equal(t, want, got, branch)
	}

	_, err := g.BranchExists(t.Context(), filepath.Join(home, "missing.git"), "trunk")
	require.Error(t, err)
}

func TestDeleteBranch(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	gitOutput(t, "--git-dir="+src, "branch", "feature", "trunk")
	gitOutput(t, "--git-dir="+src, "update-ref", "refs/heads/unmerged",
		gitOutput(t, "--git-dir="+src, "commit-tree", "-m", "x", "trunk^{tree}"))
	g := gitcli.New()

	// A branch merged into HEAD, the default branch of the bare repository, is deleted without force.
	require.NoError(t, g.DeleteBranch(t.Context(), src, "feature", git.DeleteBranchOpt{Force: false}))

	// An unmerged branch is deleted only with force.
	require.Error(t, g.DeleteBranch(t.Context(), src, "unmerged", git.DeleteBranchOpt{Force: false}))
	require.NoError(t, g.DeleteBranch(t.Context(), src, "unmerged", git.DeleteBranchOpt{Force: true}))
	assert.Equal(t, "refs/heads/trunk", gitOutput(t, "--git-dir="+src, "for-each-ref", "--format=%(refname)", "refs/heads/"))

	require.Error(t, g.DeleteBranch(t.Context(), src, "missing", git.DeleteBranchOpt{Force: true}))
}

func TestSetUpstream(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	dir := cloneBare(t, home, src)
	gitOutput(t, "--git-dir="+dir, "fetch", "--quiet", "origin")
	g := gitcli.New()

	require.NoError(t, g.SetUpstream(t.Context(), dir, "trunk", git.RemoteBranch(git.RemoteOrigin, "trunk")))
	assert.Equal(t, "origin", gitOutput(t, "--git-dir="+dir, "config", "branch.trunk.remote"))
	assert.Equal(t, "refs/heads/trunk", gitOutput(t, "--git-dir="+dir, "config", "branch.trunk.merge"))

	require.Error(t, g.SetUpstream(t.Context(), dir, "trunk", "origin/missing"))
}

func TestRemoteBranchExists(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	dir := cloneBare(t, home, src)
	gitOutput(t, "--git-dir="+dir, "fetch", "--quiet", "origin")
	g := gitcli.New()

	for branch, want := range map[string]bool{"trunk": true, "missing": false} {
		got, err := g.RemoteBranchExists(t.Context(), dir, git.RemoteOrigin, branch)
		require.NoError(t, err)
		assert.Equal(t, want, got, branch)
	}

	got, err := g.RemoteBranchExists(t.Context(), dir, "upstream", "trunk")
	require.NoError(t, err)
	assert.False(t, got)

	// A local branch is not a remote branch.
	got, err = g.RemoteBranchExists(t.Context(), src, git.RemoteOrigin, "trunk")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestAddWorktreeNewBranch(t *testing.T) {
	t.Run("tracking a remote branch", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		gitOutput(t, "--git-dir="+src, "branch", "feature/foo", "trunk")
		dir := cloneBare(t, home, src)
		gitOutput(t, "--git-dir="+dir, "branch", "--quiet", "--delete", "feature/foo")
		gitOutput(t, "--git-dir="+dir, "fetch", "--quiet", "origin")
		worktreeDir := filepath.Join(home, "dst", "feature", "foo")

		err := gitcli.New().AddWorktreeNewBranch(t.Context(), dir, "feature/foo", worktreeDir, git.NewBranchOpt{
			StartPoint: "origin/feature/foo",
			Track:      true,
		})
		require.NoError(t, err)

		assert.Equal(t, "feature/foo", gitOutput(t, "-C", worktreeDir, "branch", "--show-current"))
		assert.Equal(t, "origin/feature/foo", gitOutput(t, "-C", worktreeDir, "rev-parse", "--abbrev-ref", "@{upstream}"))
	})

	t.Run("without tracking", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		dir := cloneBare(t, home, src)
		gitOutput(t, "--git-dir="+dir, "fetch", "--quiet", "origin")
		worktreeDir := filepath.Join(home, "dst", "new")

		err := gitcli.New().AddWorktreeNewBranch(t.Context(), dir, "new", worktreeDir, git.NewBranchOpt{
			StartPoint: "origin/trunk",
			Track:      false,
		})
		require.NoError(t, err)

		assert.Equal(t, "new", gitOutput(t, "-C", worktreeDir, "branch", "--show-current"))
		assert.Equal(t,
			gitOutput(t, "--git-dir="+dir, "rev-parse", "origin/trunk"),
			gitOutput(t, "-C", worktreeDir, "rev-parse", "HEAD"),
		)
		_, err = exec.CommandContext(t.Context(), "git", "-C", worktreeDir, "rev-parse", "--abbrev-ref", "@{upstream}").Output()
		require.Error(t, err, "the branch must have no upstream")
	})

	t.Run("fails on an existing branch", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)
		gitOutput(t, "--git-dir="+src, "branch", "feature", "trunk")

		err := gitcli.New().AddWorktreeNewBranch(t.Context(), src, "feature", filepath.Join(home, "src", "feature"), git.NewBranchOpt{
			StartPoint: "trunk",
			Track:      false,
		})
		require.Error(t, err)
	})

	t.Run("fails on a missing start point", func(t *testing.T) {
		home := setupGit(t)
		src := initBareWithCommit(t, home)

		err := gitcli.New().AddWorktreeNewBranch(t.Context(), src, "new", filepath.Join(home, "src", "new"), git.NewBranchOpt{
			StartPoint: "missing",
			Track:      false,
		})
		require.Error(t, err)
	})
}

func TestRemoveWorktree(t *testing.T) {
	t.Run("removes a clean worktree", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		worktreeDir := filepath.Join(home, "src", "feature", "foo")
		g := gitcli.New()
		require.NoError(t, g.AddWorktreeNewBranch(t.Context(), bareDir, "feature/foo", worktreeDir, git.NewBranchOpt{StartPoint: "trunk", Track: false}))

		err := g.RemoveWorktree(t.Context(), bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false})
		require.NoError(t, err)

		assert.NoDirExists(t, worktreeDir)
		assert.NotContains(t, gitOutput(t, "--git-dir="+bareDir, "worktree", "list"), worktreeDir)
		// The branch is kept.
		gitOutput(t, "--git-dir="+bareDir, "show-ref", "--verify", "refs/heads/feature/foo")
	})

	t.Run("refuses a dirty worktree without force", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		worktreeDir := filepath.Join(home, "src", "feature")
		g := gitcli.New()
		require.NoError(t, g.AddWorktreeNewBranch(t.Context(), bareDir, "feature", worktreeDir, git.NewBranchOpt{StartPoint: "trunk", Track: false}))
		require.NoError(t, os.WriteFile(filepath.Join(worktreeDir, "untracked"), nil, 0o600))

		err := g.RemoveWorktree(t.Context(), bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: false})
		require.Error(t, err)
		assert.DirExists(t, worktreeDir)

		err = g.RemoveWorktree(t.Context(), bareDir, worktreeDir, git.RemoveWorktreeOpt{Force: true})
		require.NoError(t, err)
		assert.NoDirExists(t, worktreeDir)
	})

	t.Run("fails on a directory that is not a worktree", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		dir := filepath.Join(home, "src", "other")
		require.NoError(t, os.MkdirAll(dir, 0o755))

		err := gitcli.New().RemoveWorktree(t.Context(), bareDir, dir, git.RemoveWorktreeOpt{Force: true})
		require.Error(t, err)
		assert.DirExists(t, dir)
	})
}

func TestWorktrees(t *testing.T) {
	home := setupGit(t)
	bareDir := initBareWithCommit(t, home)
	g := gitcli.New()
	featureDir := filepath.Join(home, "src", "feature", "foo bar")
	detachedDir := filepath.Join(home, "src", "detached")
	prunableDir := filepath.Join(home, "src", "prunable")
	require.NoError(t, g.AddWorktreeNewBranch(t.Context(), bareDir, "feature/foo", featureDir, git.NewBranchOpt{StartPoint: "trunk", Track: false}))
	gitOutput(t, "--git-dir="+bareDir, "worktree", "add", "--quiet", "--detach", detachedDir, "trunk")
	require.NoError(t, g.AddWorktreeNewBranch(t.Context(), bareDir, "prunable", prunableDir, git.NewBranchOpt{StartPoint: "trunk", Track: false}))
	require.NoError(t, os.RemoveAll(prunableDir))

	got, err := g.Worktrees(t.Context(), bareDir)
	require.NoError(t, err)

	// git may resolve symlinks in the paths, as of a temporary directory on macOS.
	for i := range got {
		got[i].Dir = filepath.Base(got[i].Dir)
	}
	assert.ElementsMatch(t, []git.Worktree{
		{Dir: "trunk", Branch: "trunk"},
		{Dir: "foo bar", Branch: "feature/foo"},
		{Dir: "detached", Branch: ""},
	}, got)
}

func TestWorktreesOfEmptyRepository(t *testing.T) {
	home := setupGit(t)
	bareDir := filepath.Join(home, "project.git")
	require.NoError(t, gitcli.New().Init(t.Context(), bareDir, git.InitOpt{DefaultBranch: opt.None[string](), Bare: true}))

	got, err := gitcli.New().Worktrees(t.Context(), bareDir)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestHeadCommit(t *testing.T) {
	t.Run("a commit", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		worktreeDir := filepath.Join(home, "src", "feature")
		g := gitcli.New()
		require.NoError(t, g.AddWorktreeNewBranch(t.Context(), bareDir, "feature", worktreeDir, git.NewBranchOpt{StartPoint: "trunk", Track: false}))
		gitOutput(t, "-C", worktreeDir, "commit", "--allow-empty", "-m", "feature")

		got, ok, err := g.HeadCommit(t.Context(), worktreeDir)
		require.NoError(t, err)
		assert.True(t, ok)
		// The HEAD of the worktree, not of the bare repository.
		assert.Equal(t, gitOutput(t, "--git-dir="+bareDir, "rev-parse", "feature"), got)
		assert.NotEqual(t, gitOutput(t, "--git-dir="+bareDir, "rev-parse", "trunk"), got)
	})

	t.Run("a detached HEAD", func(t *testing.T) {
		home := setupGit(t)
		bareDir := initBareWithCommit(t, home)
		worktreeDir := filepath.Join(home, "src", "detached")
		gitOutput(t, "--git-dir="+bareDir, "worktree", "add", "--quiet", "--detach", worktreeDir, "trunk")

		got, ok, err := gitcli.New().HeadCommit(t.Context(), worktreeDir)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, gitOutput(t, "--git-dir="+bareDir, "rev-parse", "trunk"), got)
	})

	t.Run("an unborn branch", func(t *testing.T) {
		home := setupGit(t)
		bareDir := filepath.Join(home, "project", "project.git")
		worktreeDir := filepath.Join(home, "project", "main")
		g := gitcli.New()
		require.NoError(t, g.Init(t.Context(), bareDir, git.InitOpt{DefaultBranch: opt.Some("main"), Bare: true}))
		require.NoError(t, g.AddWorktree(t.Context(), bareDir, "main", worktreeDir, git.AddWorktreeOpt{Orphan: true, NoCheckout: false}))

		got, ok, err := g.HeadCommit(t.Context(), worktreeDir)
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Empty(t, got)
	})

	t.Run("fails outside a repository", func(t *testing.T) {
		home := setupGit(t)

		_, _, err := gitcli.New().HeadCommit(t.Context(), home)
		require.Error(t, err)
	})
}

func TestRemoteBranches(t *testing.T) {
	home := setupGit(t)
	src := initBareWithCommit(t, home)
	gitOutput(t, "--git-dir="+src, "branch", "feature/foo", "trunk")
	dst := cloneBare(t, home, src)
	gitOutput(t, "--git-dir="+dst, "fetch", "--quiet", "origin")
	gitOutput(t, "--git-dir="+dst, "remote", "set-head", "origin", "trunk")
	// Another remote's branches are not listed.
	gitOutput(t, "--git-dir="+dst, "update-ref", "refs/remotes/upstream/other", "trunk")

	got, err := gitcli.New().RemoteBranches(t.Context(), dst, "origin")
	require.NoError(t, err)
	assert.Equal(t, []string{"feature/foo", "trunk"}, got)

	got, err = gitcli.New().RemoteBranches(t.Context(), dst, "missing")
	require.NoError(t, err)
	assert.Empty(t, got)
}
