package tmuxcli_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/tmux"
	"github.com/Ryooooooga/git-wx/tmux/tmuxcli"
)

func TestSanitizeSessionName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  tmux.SessionName
	}{
		{input: "project", want: "project"},
		{input: "github.com/user/project", want: "github_com/user/project"},
		{input: "example.com:2222/user/my.project", want: "example_com_2222/user/my_project"},
		{input: "a-b_c/d", want: "a-b_c/d"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tmuxcli.New().SanitizeSessionName(tt.input))
		})
	}
}

// setupTmux points tmux at a server of its own, which is killed at the end of the test. As it sets
// environment variables, tests that use it cannot run in parallel.
func setupTmux(t *testing.T) {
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

func tmuxOutput(t *testing.T, args ...string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "tmux", args...).CombinedOutput()
	require.NoError(t, err, "tmux %v: %s", args, out)

	return strings.TrimSpace(string(out))
}

func TestHasSessionWithoutServer(t *testing.T) {
	setupTmux(t)

	got, err := tmuxcli.New().HasSession(t.Context(), "project")
	require.NoError(t, err)
	assert.False(t, got)
}

func TestSessionsWithoutServer(t *testing.T) {
	setupTmux(t)

	got, err := tmuxcli.New().Sessions(t.Context())
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSessions(t *testing.T) {
	setupTmux(t)
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(t.Context(), "github_com/user/project", "main", t.TempDir()))
	require.NoError(t, tm.NewSession(t.Context(), "github_com/user/other", "main", t.TempDir()))

	got, err := tm.Sessions(t.Context())
	require.NoError(t, err)
	assert.ElementsMatch(t, []tmux.SessionName{"github_com/user/project", "github_com/user/other"}, got)
}

func TestNewSession(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	dir := t.TempDir()
	session := tm.SanitizeSessionName("github.com/user/project")

	require.NoError(t, tm.NewSession(ctx, session, "main", dir))

	got, err := tm.HasSession(ctx, session)
	require.NoError(t, err)
	assert.True(t, got)

	assert.Equal(t,
		"github_com/user/project:main",
		tmuxOutput(t, "list-windows", "-a", "-F", "#{session_name}:#{window_name}"),
	)
	// pane_current_path is of the process in the pane, which may not have changed its directory
	// yet: pane_start_path is the directory the pane was started in, as given.
	assert.Equal(t, dir, tmuxOutput(t, "display-message", "-p", "-t", "=github_com/user/project:", "#{pane_start_path}"))
}

func TestHasSessionMatchesExactName(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "github_com/user/project", "main", t.TempDir()))

	for _, session := range []tmux.SessionName{"github_com/user/proj", "github_com/user/project-2", "github*"} {
		got, err := tm.HasSession(ctx, session)
		require.NoError(t, err)
		assert.False(t, got, session)
	}
}

func TestNewSessionFailsOnDuplicate(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "project", "main", t.TempDir()))

	err := tm.NewSession(ctx, "project", "main", t.TempDir())
	require.ErrorContains(t, err, "duplicate session")
}

func TestHasSessionNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := tmuxcli.New().HasSession(t.Context(), "project")
	require.ErrorIs(t, err, exec.ErrNotFound)
}

func TestNewWindow(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "github_com/user/project", "main", t.TempDir()))
	require.NoError(t, tm.NewSession(ctx, "github_com/user/project-2", "main", t.TempDir()))

	window, err := tm.NewWindow(ctx, "github_com/user/project", "v1.2:x", t.TempDir())
	require.NoError(t, err)
	assert.Regexp(t, `^@\d+$`, string(window))

	// The window is added to the exact session in the background. Indexes depend on the user's
	// base-index, so only names and which one is active are compared.
	assert.Equal(t,
		"main:1\nv1.2:x:0",
		tmuxOutput(t, "list-windows", "-t", "=github_com/user/project", "-F", "#{window_name}:#{window_active}"),
	)
	assert.Equal(t, "main", tmuxOutput(t, "list-windows", "-t", "=github_com/user/project-2", "-F", "#{window_name}"))
	assert.Equal(t, "v1.2:x", tmuxOutput(t, "display-message", "-p", "-t", string(window), "#{window_name}"))
}

func TestNewWindowFailsOnMissingSession(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "project-2", "main", t.TempDir()))

	_, err := tm.NewWindow(ctx, "project", "main", t.TempDir())
	require.Error(t, err)
}

func TestSelectWindow(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "project", "main", t.TempDir()))
	window, err := tm.NewWindow(ctx, "project", "feature", t.TempDir())
	require.NoError(t, err)

	require.NoError(t, tm.SelectWindow(ctx, window))
	assert.Equal(t, "feature", tmuxOutput(t, "display-message", "-p", "-t", "=project:", "#{window_name}"))

	require.Error(t, tm.SelectWindow(ctx, "@999"))
}

func TestWindows(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "project", "main", t.TempDir()))
	require.NoError(t, tm.NewSession(ctx, "project-2", "other", t.TempDir()))
	window, err := tm.NewWindow(ctx, "project", "feature/foo:x", t.TempDir())
	require.NoError(t, err)

	got, err := tm.Windows(ctx, "project")
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "main", got[0].Name)
	assert.Regexp(t, `^@\d+$`, string(got[0].ID))
	assert.Equal(t, tmux.Window{ID: window, Name: "feature/foo:x"}, got[1])

	_, err = tm.Windows(ctx, "missing")
	require.Error(t, err)
}

func TestKillWindow(t *testing.T) {
	setupTmux(t)

	ctx := t.Context()
	tm := tmuxcli.New()
	require.NoError(t, tm.NewSession(ctx, "project", "main", t.TempDir()))
	window, err := tm.NewWindow(ctx, "project", "feature", t.TempDir())
	require.NoError(t, err)

	require.NoError(t, tm.KillWindow(ctx, window))
	assert.Equal(t, "main", tmuxOutput(t, "list-windows", "-t", "=project", "-F", "#{window_name}"))

	require.Error(t, tm.KillWindow(ctx, "@999"))
}
