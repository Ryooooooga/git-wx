//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package cli

import (
	"context"
	"strings"

	"github.com/posener/complete"
)

// Completer lists the candidates of the arguments for the shell completion.
type Completer interface {
	// CompleteRepositories returns the repositories open takes, given what is typed so far.
	CompleteRepositories(ctx context.Context, typed string) ([]string, error)
	// CompleteWorktrees returns the worktrees of the repository of the current directory.
	CompleteWorktrees(ctx context.Context) ([]string, error)
	// CompleteBranches returns the branches of the repository of the current directory that add
	// can add.
	CompleteBranches(ctx context.Context) ([]string, error)
}

const (
	predictorRepository = "repository"
	predictorWorktree   = "worktree"
	predictorBranch     = "branch"
	predictorSwitch     = "switch"
	predictorDir        = "dir"
)

// predictors returns the predictors the arguments name in their completion-predictor tags. A
// predictor that fails predicts nothing, as the completion has no way to show the error.
func predictors(ctx context.Context, c Completer) map[string]complete.Predictor {
	worktrees := func(complete.Args) []string { return orNothing(c.CompleteWorktrees(ctx)) }
	branches := func(complete.Args) []string { return orNothing(c.CompleteBranches(ctx)) }

	return map[string]complete.Predictor{
		predictorRepository: complete.PredictFunc(func(a complete.Args) []string {
			return orNothing(c.CompleteRepositories(ctx, a.Last))
		}),
		predictorWorktree: complete.PredictFunc(worktrees),
		predictorBranch:   complete.PredictFunc(branches),
		predictorDir:      complete.PredictDirs("*"),
		// switch --create takes a branch to add, and otherwise a worktree.
		predictorSwitch: complete.PredictFunc(func(a complete.Args) []string {
			if hasCreateFlag(a.Completed) {
				return branches(a)
			}
			return worktrees(a)
		}),
	}
}

func orNothing(candidates []string, err error) []string {
	if err != nil {
		return nil
	}
	return candidates
}

// hasCreateFlag reports whether args have --create or -c, alone or among other short flags.
func hasCreateFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--create" {
			return true
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "c") {
			return true
		}
	}
	return false
}
