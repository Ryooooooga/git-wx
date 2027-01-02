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

// TestZshCompletionOfGitSubcommand runs _git-wx as the completion of git that comes with zsh calls
// it, and _git_wx as the one that comes with git does, with compadd that prints the candidates and
// a fake binary that prints the line it is asked to complete, or nothing for a word ending in zz.
func TestZshCompletionOfGitSubcommand(t *testing.T) {
	t.Parallel()

	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh is not installed")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "git-wx")
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\ncase $COMP_LINE in *zz) exit;; esac\nprintf '%s\\n' \"$COMP_LINE\" second\n"), 0o700))

	script, err := cli.CompletionScript("zsh", bin)
	require.NoError(t, err)

	tests := []struct {
		name string
		call string
		want string
	}{
		{
			name: "_git-wx",
			call: `words=(wx switch fo) CURRENT=3 PREFIX=fo; _git-wx`,
			want: "<git-wx switch fo><second>",
		},
		{
			name: "_git_wx",
			call: `words=(git wx switch fo) CURRENT=2 PREFIX=fo; __git_cmd_idx=1 cword=3 _ret=1
emulate ksh -c _git_wx; printf '(%s)' $_ret`,
			want: "<git-wx switch fo><second>(0)",
		},
		{
			name: "_git_wx after options of git",
			call: `words=(git -C /tmp wx '') CURRENT=2 PREFIX=; __git_cmd_idx=3 cword=4 _ret=1
emulate ksh -c _git_wx; printf '(%s)' $_ret`,
			want: "<git-wx ><second>(0)",
		},
		{
			name: "_git-wx without candidates",
			call: `words=(wx open zz) CURRENT=3 PREFIX=zz; _git-wx`,
			want: "default",
		},
		{
			name: "_git_wx without candidates",
			call: `words=(git wx open zz) CURRENT=3 PREFIX=zz; __git_cmd_idx=1 cword=3 _ret=1
emulate ksh -c _git_wx; printf '(%s)' $_ret`,
			want: "(1)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd := exec.CommandContext(t.Context(), zsh, "-f", "-c",
				script+`
compadd() { shift; printf '<%s>' "$@"; }
_default() { print -n default; }
`+tt.call)
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			assert.Equal(t, tt.want, strings.TrimSpace(string(out)))
		})
	}
}
