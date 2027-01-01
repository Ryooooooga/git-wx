package execx_test

import (
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/utils/execx"
)

func TestOutput(t *testing.T) {
	t.Parallel()

	t.Run("returns stdout without stderr", func(t *testing.T) {
		t.Parallel()

		out, err := execx.Output(t.Context(), "sh", "-c", "echo out; echo err >&2")
		require.NoError(t, err)
		assert.Equal(t, "out\n", out)
	})

	t.Run("returns an error with the args, exit code and stderr on failure", func(t *testing.T) {
		t.Parallel()

		out, err := execx.Output(t.Context(), "sh", "-c", "echo out; echo '  oops  ' >&2; exit 3")
		require.Error(t, err)
		assert.Empty(t, out)

		var execErr *execx.Error
		require.ErrorAs(t, err, &execErr)
		assert.Equal(t, []string{"sh", "-c", "echo out; echo '  oops  ' >&2; exit 3"}, execErr.Args)
		assert.Equal(t, "  oops  \n", execErr.Stderr)
		assert.Equal(t, "sh -c echo out; echo '  oops  ' >&2; exit 3: exit status 3: oops", err.Error())

		code, ok := execx.ExitCode(err)
		assert.True(t, ok)
		assert.Equal(t, 3, code)
	})

	t.Run("omits empty stderr from the message", func(t *testing.T) {
		t.Parallel()

		_, err := execx.Output(t.Context(), "sh", "-c", "exit 1")
		require.EqualError(t, err, "sh -c exit 1: exit status 1")
	})

	t.Run("returns a non-exit error when the command is not found", func(t *testing.T) {
		t.Parallel()

		_, err := execx.Output(t.Context(), "git-wx-no-such-command")
		require.ErrorIs(t, err, exec.ErrNotFound)

		_, ok := execx.ExitCode(err)
		assert.False(t, ok)
	})
}

func TestRun(t *testing.T) {
	t.Parallel()

	t.Run("succeeds", func(t *testing.T) {
		t.Parallel()

		require.NoError(t, execx.Run(t.Context(), "true"))
	})

	t.Run("returns the exit code on failure", func(t *testing.T) {
		t.Parallel()

		err := execx.Run(t.Context(), "sh", "-c", "exit 4")
		require.EqualError(t, err, "sh -c exit 4: exit status 4")

		code, ok := execx.ExitCode(err)
		assert.True(t, ok)
		assert.Equal(t, 4, code)
	})
}

func TestExitCode(t *testing.T) {
	t.Parallel()

	_, ok := execx.ExitCode(assert.AnError)
	assert.False(t, ok)

	_, ok = execx.ExitCode(nil)
	assert.False(t, ok)
}
