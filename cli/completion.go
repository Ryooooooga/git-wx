package cli

import (
	"embed"
	"fmt"
	"os"
	"strings"

	"github.com/alecthomas/kong"
)

// completionCmd prints the shell code that registers the completion of both `git-wx` and `git wx`.
// The completion itself is done by the binary, which kongcompletion.Register makes answer
// COMP_LINE.
type completionCmd struct {
	Shell string `arg:"" enum:"bash,zsh,fish" help:"The shell: bash, zsh or fish"`
}

func (c *completionCmd) Run(kongCtx *kong.Context) error {
	bin, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to locate %s: %w", name, err)
	}

	script, err := CompletionScript(c.Shell, bin)
	if err != nil {
		return err
	}

	_, err = fmt.Fprint(kongCtx.Stdout, script)
	return err
}

//go:embed completions/git-wx.*
var completionScripts embed.FS

// CompletionScript returns the shell code that completes `git-wx` and `git wx` by running bin.
func CompletionScript(shell string, bin string) (string, error) {
	script, err := completionScripts.ReadFile("completions/git-wx." + shell)
	if err != nil {
		return "", fmt.Errorf("unsupported shell: %s", shell)
	}

	return strings.ReplaceAll(string(script), "@BIN@", shellQuote(bin)), nil
}

// shellQuote quotes s for bash, zsh and fish.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
