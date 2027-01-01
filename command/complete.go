package command

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
)

// Completer lists the candidates of the arguments for the shell completion.
type Completer struct {
	config config.Config
	git    git.Git
}

func NewCompleter(
	config config.Config,
	git git.Git,
) *Completer {
	return &Completer{
		config: config,
		git:    git,
	}
}

// CompleteRepositories returns the repositories as open finds them: each as the shortest end of its
// name that no other name ends with, such as <project>. If typed has a slash, it returns the longer
// ends too, up to the whole name.
func (c *Completer) CompleteRepositories(ctx context.Context, typed string) ([]string, error) {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return nil, err
	}

	repos, err := repositories.List(rootDir)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(repos))
	for _, repo := range repos {
		names = append(names, repo.Name())
	}

	candidates := []string{}
	for _, name := range names {
		segments := strings.Split(name, "/")
		for n := 1; n <= len(segments); n++ {
			end := strings.Join(segments[len(segments)-n:], "/")
			if n < len(segments) && countEndingWith(names, end) > 1 {
				continue
			}

			candidates = append(candidates, end)
			if !strings.Contains(typed, "/") {
				break
			}
		}
	}

	slices.Sort(candidates)
	return slices.Compact(candidates), nil
}

// countEndingWith counts the names that are end or end with /end.
func countEndingWith(names []string, end string) int {
	count := 0
	for _, name := range names {
		if name == end || strings.HasSuffix(name, "/"+end) {
			count++
		}
	}
	return count
}

// CompleteWorktrees returns the worktrees of the repository of the current directory, as the paths of
// their directories from the project directory, which are the arguments remove and switch take.
func (c *Completer) CompleteWorktrees(ctx context.Context) ([]string, error) {
	repo, _, err := currentRepository(ctx, c.config)
	if err != nil {
		return nil, err
	}

	worktrees, err := c.git.Worktrees(ctx, repo.BareDir())
	if err != nil {
		return nil, err
	}

	candidates := []string{}
	for _, wt := range worktrees {
		// The project directory has its symlinks resolved, and git may not have resolved them.
		dir, err := filepath.EvalSymlinks(wt.Dir)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(repo.ProjectDir, dir)
		if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
			continue
		}
		candidates = append(candidates, filepath.ToSlash(rel))
	}

	slices.Sort(candidates)
	return candidates, nil
}

// CompleteBranches returns the local branches and the branches of origin of the repository of the
// current directory that have no worktree, which are those add can add.
func (c *Completer) CompleteBranches(ctx context.Context) ([]string, error) {
	repo, _, err := currentRepository(ctx, c.config)
	if err != nil {
		return nil, err
	}
	bareDir := repo.BareDir()

	local, err := c.git.LocalBranches(ctx, bareDir)
	if err != nil {
		return nil, err
	}
	remote, err := c.git.RemoteBranches(ctx, bareDir, git.RemoteOrigin)
	if err != nil {
		return nil, err
	}
	worktrees, err := c.git.Worktrees(ctx, bareDir)
	if err != nil {
		return nil, err
	}

	checkedOut := make([]string, 0, len(worktrees))
	for _, wt := range worktrees {
		checkedOut = append(checkedOut, wt.Branch)
	}

	candidates := slices.DeleteFunc(slices.Concat(local, remote), func(branch string) bool {
		return slices.Contains(checkedOut, branch)
	})

	slices.Sort(candidates)
	return slices.Compact(candidates), nil
}
