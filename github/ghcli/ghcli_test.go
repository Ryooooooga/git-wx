package ghcli_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/github/ghcli"
	"github.com/Ryooooooga/git-wx/utils/execx"
)

// fakeGH puts a fake gh that runs script first in PATH, and returns the file it writes its
// arguments to. As it sets PATH, tests that use it cannot run in parallel.
func fakeGH(t *testing.T, script string) string {
	t.Helper()

	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	content := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$@" > '%s'
%s
`, argsFile, script)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte(content), 0o700)) //nolint:gosec // The fake gh must be executable.

	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	return argsFile
}

func TestUserLogin(t *testing.T) {
	argsFile := fakeGH(t, "echo alice")

	got, err := ghcli.New().UserLogin(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "alice", got)

	args, err := os.ReadFile(argsFile)
	require.NoError(t, err)
	assert.Equal(t, "api\nuser\n--jq\n.login\n", string(args))
}

func TestUserLoginEmpty(t *testing.T) {
	fakeGH(t, "echo")

	_, err := ghcli.New().UserLogin(t.Context())
	require.Error(t, err)
}

func TestUserLoginFails(t *testing.T) {
	fakeGH(t, "echo 'gh auth login required' >&2; exit 4")

	_, err := ghcli.New().UserLogin(t.Context())

	var execErr *execx.Error
	require.ErrorAs(t, err, &execErr)
	assert.Contains(t, execErr.Stderr, "gh auth login required")

	code, ok := execx.ExitCode(err)
	assert.True(t, ok)
	assert.Equal(t, 4, code)
}

func TestUserLoginNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := ghcli.New().UserLogin(t.Context())
	require.ErrorIs(t, err, exec.ErrNotFound)
}
