package command_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/command"
)

func TestRunListIntegration(t *testing.T) {
	e := newIntegrationEnv(t)
	e.setupTmux(t)
	initCmd := command.NewInitCommand(e.logger, e.config, e.git, e.tmux)
	for _, repo := range []string{"github.com/user/project", "example.com/other/b", "github.com/a-b/x", "github.com/a/x"} {
		require.NoError(t, initCmd.RunInit(t.Context(), repo, false, command.SessionModeNone))
	}
	// Only github.com/user/project has its session open.
	require.NoError(t, command.NewOpenCommand(e.logger, e.config, e.git, e.tmux).
		RunOpen(t.Context(), "github.com/user/project", command.SessionModeDetach))
	// Not repositories: no bare repository named after the project.
	writeFile(t, filepath.Join(e.rootDir, "github.com", "user", "plain", "file"), "")

	t.Run("prints the names", func(t *testing.T) {
		var out bytes.Buffer
		err := command.NewListCommand(e.logger, e.config, e.tmux, &out).RunList(t.Context(), false)
		require.NoError(t, err)

		assert.Equal(t, "  example.com/other/b\n  github.com/a-b/x\n  github.com/a/x\n* github.com/user/project\n", out.String())
	})

	t.Run("prints the full paths", func(t *testing.T) {
		var out bytes.Buffer
		err := command.NewListCommand(e.logger, e.config, e.tmux, &out).RunList(t.Context(), true)
		require.NoError(t, err)

		assert.Equal(t, "  "+filepath.Join(e.rootDir, "example.com", "other", "b")+"\n"+
			"  "+filepath.Join(e.rootDir, "github.com", "a-b", "x")+"\n"+
			"  "+filepath.Join(e.rootDir, "github.com", "a", "x")+"\n"+
			"* "+e.projectDir+"\n", out.String())
		assert.NotContains(t, e.log.String(), "level=WARN")
	})
}
