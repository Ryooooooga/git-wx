package command_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git/gitcli"
	"github.com/Ryooooooga/git-wx/tmux/tmuxcli"
)

// integrationSession is the tmux session of the repository github.com/user/project.
const integrationSession = "github_com/user/project"

// integrationEnv runs commands against real git, and with setupTmux real tmux, isolated from the
// user's config and tmux server. As it sets environment variables and tests change the current
// directory, tests that use it cannot run in parallel.
type integrationEnv struct {
	home    string
	rootDir string
	// remoteDir holds the bare repositories that https://github.com/<user>/<project> points to.
	remoteDir string
	// projectDir is the project directory of github.com/user/project.
	projectDir string
	bareDir    string

	log    *bytes.Buffer
	logger *slog.Logger
	git    *gitcli.Git
	tmux   *tmuxcli.Tmux
	config *config.RealConfig
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	t.Helper()

	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	rootDir := filepath.Join(home, "src")
	remoteDir := filepath.Join(home, "remote")

	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")

	gitconfig := fmt.Sprintf(`[wx]
	root = %s
	user = user
[init]
	defaultBranch = main
[url "file://%s/"]
	insteadOf = https://github.com/
[protocol "file"]
	allow = always
`, rootDir, remoteDir)
	require.NoError(t, os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o600))

	var log bytes.Buffer
	g := gitcli.New()
	projectDir := filepath.Join(rootDir, "github.com", "user", "project")

	return &integrationEnv{
		home:       home,
		rootDir:    rootDir,
		remoteDir:  remoteDir,
		projectDir: projectDir,
		bareDir:    filepath.Join(projectDir, "project.git"),
		log:        &log,
		logger:     slog.New(slog.NewTextHandler(&log, nil)),
		git:        g,
		tmux:       tmuxcli.New(),
		// The user is in the config, so GitHub is never asked.
		config: config.NewConfig(g, nil),
	}
}

// setupTmux points tmux at a server of its own, which is killed at the end of the test.
func (e *integrationEnv) setupTmux(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}

	// t.TempDir can be too long for a socket path.
	dir, err := os.MkdirTemp("", "git-wx-tmux")
	require.NoError(t, err)

	t.Setenv("TMUX_TMPDIR", dir)
	t.Setenv("TMUX", "")
	t.Cleanup(func() {
		_ = exec.Command("tmux", "kill-server").Run()
		_ = os.RemoveAll(dir)
	})
}

// worktreeDir returns the directory of the worktree of branch of github.com/user/project.
func (e *integrationEnv) worktreeDir(branch string) string {
	return filepath.Join(e.projectDir, branch)
}

// createRemote creates the bare repository that https://github.com/user/project points to, with a
// commit adding the file README.md on each of branches, the first of which is its HEAD.
func (e *integrationEnv) createRemote(t *testing.T, branches ...string) {
	t.Helper()

	remote := filepath.Join(e.remoteDir, "user", "project")
	run(t, "git", "init", "--quiet", "--bare", "--initial-branch=main", remote)
	if len(branches) == 0 {
		return
	}

	work := filepath.Join(e.home, "work-remote")
	run(t, "git", "clone", "--quiet", remote, work)
	for i, branch := range branches {
		if i == 0 {
			run(t, "git", "-C", work, "switch", "--quiet", "--orphan", branch)
		} else {
			run(t, "git", "-C", work, "switch", "--quiet", "--create", branch, branches[0])
		}
		writeFile(t, filepath.Join(work, "README.md"), branch)
		run(t, "git", "-C", work, "add", "README.md")
		run(t, "git", "-C", work, "commit", "--quiet", "-m", branch)
		run(t, "git", "-C", work, "push", "--quiet", "origin", branch)
	}
	run(t, "git", "-C", remote, "symbolic-ref", "HEAD", "refs/heads/"+branches[0])
	require.NoError(t, os.RemoveAll(work))
}

// run runs a command for the test and returns its trimmed output.
func run(t *testing.T, name string, args ...string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), name, args...).CombinedOutput()
	require.NoError(t, err, "%s %v: %s", name, args, out)

	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}

// branches returns the local branches of the git directory gitDir.
func branches(t *testing.T, gitDir string) []string {
	t.Helper()

	return strings.Fields(run(t, "git", "--git-dir="+gitDir, "branch", "--format=%(refname:short)"))
}

// windows returns the names of the windows of the session of github.com/user/project, in order.
func windows(t *testing.T) []string {
	t.Helper()

	return strings.Split(run(t, "tmux", "list-windows", "-t", "="+integrationSession+":", "-F", "#{window_name}"), "\n")
}

// activeWindow returns the name of the current window of the session of github.com/user/project.
func activeWindow(t *testing.T) string {
	t.Helper()

	return run(t, "tmux", "display-message", "-p", "-t", "="+integrationSession+":", "#{window_name}")
}

// cloneProject clones github.com/user/project, whose remote has the branches main and topic, with
// clone and without a session.
func (e *integrationEnv) cloneProject(t *testing.T) {
	t.Helper()

	e.createRemote(t, "main", "topic")
	cmd := command.NewCloneCommand(e.logger, e.config, e.git, e.tmux)
	require.NoError(t, cmd.RunClone(t.Context(), "user/project", false, command.SessionModeNone))
}

// addWorktree adds a worktree of the new branch from main to github.com/user/project with git.
func (e *integrationEnv) addWorktree(t *testing.T, branch string) string {
	t.Helper()

	dir := e.worktreeDir(branch)
	run(t, "git", "--git-dir="+e.bareDir, "worktree", "add", "--quiet", "-b", branch, dir, "main")

	return dir
}
