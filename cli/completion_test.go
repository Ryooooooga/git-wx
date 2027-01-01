package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Ryooooooga/git-wx/cli"
)

func TestCompletionScript(t *testing.T) {
	t.Parallel()

	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()

			got, err := cli.CompletionScript(shell, "/path/to/it's/git-wx")
			require.NoError(t, err)

			assert.NotContains(t, got, "@BIN@")
			assert.Contains(t, got, `'/path/to/it'\''s/git-wx'`)
		})
	}

	t.Run("unsupported shell", func(t *testing.T) {
		t.Parallel()

		_, err := cli.CompletionScript("tcsh", "/bin/git-wx")
		require.ErrorContains(t, err, "unsupported shell")
	})
}

// TestBashCompletionOfGitSubcommand runs _git_wx as the completion of git calls it, with a fake
// binary that prints the line it is asked to complete.
func TestBashCompletionOfGitSubcommand(t *testing.T) {
	t.Parallel()

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "git-wx")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$COMP_LINE\" second\n"), 0o700))

	script, err := cli.CompletionScript("bash", bin)
	require.NoError(t, err)

	tests := []struct {
		line string
		want string
	}{
		{line: "git wx re", want: "<git-wx re ><second >"},
		{line: "git wx ", want: "<git-wx  ><second >"},
		{line: "git -C /tmp wx open -", want: "<git-wx open - ><second >"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			t.Parallel()

			cmd := exec.CommandContext(t.Context(), bash, "--norc", "--noprofile", "-c",
				script+`
COMP_LINE=$1
COMP_POINT=${#COMP_LINE}
_git_wx
printf '<%s>' "${COMPREPLY[@]}"`,
				"bash", tt.line)
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			assert.Equal(t, tt.want, strings.TrimSpace(string(out)))
		})
	}
}
