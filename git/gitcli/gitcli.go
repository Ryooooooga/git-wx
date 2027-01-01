// Package gitcli implements git.Git with the git command.
package gitcli

import (
	"context"
	"strings"

	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/utils/execx"
)

const gitCommand string = "git"

var _ git.Git = (*Git)(nil)

type Git struct{}

func New() *Git {
	return &Git{}
}

func (g *Git) output(ctx context.Context, args ...string) (string, error) {
	return execx.Output(ctx, gitCommand, args...)
}

func (g *Git) run(ctx context.Context, args ...string) error {
	return execx.Run(ctx, gitCommand, args...)
}

func (g *Git) Init(ctx context.Context, gitDir string, opt git.InitOpt) error {
	args := []string{"init", "--quiet"}
	if opt.Bare {
		args = append(args, "--bare")
	}
	if branch, ok := opt.DefaultBranch.Unwrap(); ok {
		args = append(args, "--initial-branch", branch)
	}
	args = append(args, "--", gitDir)

	_, err := g.output(ctx, args...)
	return err
}

func (g *Git) Clone(ctx context.Context, url string, gitDir string, opt git.CloneOpt) error {
	args := []string{"clone"}
	if opt.Bare {
		args = append(args, "--bare")
	}
	args = append(args, "--", url, gitDir)

	// Let git show its progress.
	return g.run(ctx, args...)
}

// GlobalConfig returns the value of key in the global git config, or an empty string if it is not
// set.
func (g *Git) GlobalConfig(ctx context.Context, key git.ConfigKey, typ git.ConfigType) (string, error) {
	args := []string{"config", "get", "--global", "--includes"}
	// git config has no string type: a value is read as-is without --type.
	if typ != git.ConfigTypeString {
		args = append(args, "--type", string(typ))
	}
	args = append(args, string(key))

	out, err := g.output(ctx, args...)
	if err != nil {
		// git config exits with 1 when the key is not set.
		if code, ok := execx.ExitCode(err); ok && code == 1 {
			return "", nil
		}
		return "", err
	}

	return strings.TrimSuffix(out, "\n"), nil
}

func (g *Git) SetLocalConfig(ctx context.Context, gitDir string, key git.ConfigKey, value string) error {
	_, err := g.output(ctx, "--git-dir="+gitDir, "config", "set", "--local", string(key), value)
	return err
}

func (g *Git) AddRemote(ctx context.Context, gitDir string, name string, url string) error {
	_, err := g.output(ctx, "--git-dir="+gitDir, "remote", "add", "--", name, url)
	return err
}

// AddWorktree adds a worktree of branch worktree at worktreeDir. With opt.Orphan, the branch is
// created as a new unborn branch.
func (g *Git) AddWorktree(ctx context.Context, gitDir string, worktree string, worktreeDir string, opt git.AddWorktreeOpt) error {
	args := []string{"--git-dir=" + gitDir, "worktree", "add", "--quiet"}
	if opt.Orphan {
		args = append(args, "--orphan", "-b", worktree, "--", worktreeDir)
	} else {
		args = append(args, "--", worktreeDir, worktree)
	}

	_, err := g.output(ctx, args...)
	return err
}
