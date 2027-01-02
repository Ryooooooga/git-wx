// Package gitcli implements git.Git with the git command.
package gitcli

import (
	"context"
	"slices"
	"strings"

	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/utils/execx"
)

const gitCommand string = "git"

const branchRefPrefix string = "refs/heads/"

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

func (g *Git) RemoteURL(ctx context.Context, gitDir string, remote string) (string, error) {
	out, err := g.output(ctx, "--git-dir="+gitDir, "remote", "get-url", "--", remote)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(out), nil
}

func (g *Git) Fetch(ctx context.Context, gitDir string, remote string) error {
	_, err := g.output(ctx, "--git-dir="+gitDir, "fetch", "--quiet", remote)
	return err
}

func (g *Git) HeadBranch(ctx context.Context, gitDir string) (string, error) {
	out, err := g.output(ctx, "--git-dir="+gitDir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(out), nil
}

func (g *Git) GitDir(ctx context.Context, worktreeDir string) (string, error) {
	out, err := g.output(ctx, "-C", worktreeDir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(out), nil
}

func (g *Git) TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := g.output(ctx, "-C", dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(out), nil
}

func (g *Git) HeadCommit(ctx context.Context, worktreeDir string) (string, bool, error) {
	out, err := g.output(ctx, "-C", worktreeDir, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		// rev-parse --verify --quiet exits with 1 when HEAD is not a commit yet.
		if code, ok := execx.ExitCode(err); ok && code == 1 {
			return "", false, nil
		}
		return "", false, err
	}

	return strings.TrimSpace(out), true, nil
}

func (g *Git) LocalBranches(ctx context.Context, gitDir string) ([]string, error) {
	return g.refs(ctx, gitDir, branchRefPrefix)
}

func (g *Git) RemoteBranches(ctx context.Context, gitDir string, remote string) ([]string, error) {
	refs, err := g.refs(ctx, gitDir, "refs/remotes/"+remote+"/")
	if err != nil {
		return nil, err
	}

	// refs/remotes/<remote>/HEAD points to the default branch of the remote.
	return slices.DeleteFunc(refs, func(ref string) bool { return ref == "HEAD" }), nil
}

// refs returns the names of the refs under prefix, without prefix.
func (g *Git) refs(ctx context.Context, gitDir string, prefix string) ([]string, error) {
	// refname:short may add a prefix to a ref whose name is ambiguous: trim the full name instead.
	out, err := g.output(ctx, "--git-dir="+gitDir, "for-each-ref", "--format=%(refname)", prefix)
	if err != nil {
		return nil, err
	}

	refs := []string{}
	for line := range strings.Lines(out) {
		if ref := strings.TrimSpace(line); ref != "" {
			refs = append(refs, strings.TrimPrefix(ref, prefix))
		}
	}

	return refs, nil
}

func (g *Git) BranchExists(ctx context.Context, gitDir string, branch string) (bool, error) {
	return g.refExists(ctx, gitDir, branchRefPrefix+branch)
}

func (g *Git) RemoteBranchExists(ctx context.Context, gitDir string, remote string, branch string) (bool, error) {
	return g.refExists(ctx, gitDir, "refs/remotes/"+remote+"/"+branch)
}

func (g *Git) refExists(ctx context.Context, gitDir string, ref string) (bool, error) {
	_, err := g.output(ctx, "--git-dir="+gitDir, "show-ref", "--verify", "--quiet", ref)
	if err != nil {
		// show-ref exits with 1 when the ref does not exist.
		if code, ok := execx.ExitCode(err); ok && code == 1 {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

func (g *Git) DeleteBranch(ctx context.Context, gitDir string, branch string, opt git.DeleteBranchOpt) error {
	args := []string{"--git-dir=" + gitDir, "branch", "--quiet", "--delete"}
	if opt.Force {
		args = append(args, "--force")
	}
	args = append(args, "--", branch)

	_, err := g.output(ctx, args...)
	return err
}

func (g *Git) SetUpstream(ctx context.Context, gitDir string, branch string, upstream string) error {
	_, err := g.output(ctx, "--git-dir="+gitDir, "branch", "--quiet", "--set-upstream-to="+upstream, "--", branch)
	return err
}

// AddWorktree adds a worktree of branch worktree at worktreeDir. With opt.Orphan, the branch is
// created as a new unborn branch. With opt.NoCheckout, the files are not checked out.
func (g *Git) AddWorktree(ctx context.Context, gitDir string, worktree string, worktreeDir string, opt git.AddWorktreeOpt) error {
	args := []string{"--git-dir=" + gitDir, "worktree", "add", "--quiet"}
	if opt.NoCheckout {
		args = append(args, "--no-checkout")
	}
	if opt.Orphan {
		args = append(args, "--orphan", "-b", worktree, "--", worktreeDir)
	} else {
		args = append(args, "--", worktreeDir, worktree)
	}

	_, err := g.output(ctx, args...)
	return err
}

func (g *Git) AddWorktreeNewBranch(ctx context.Context, gitDir string, branch string, worktreeDir string, opt git.NewBranchOpt) error {
	track := "--no-track"
	if opt.Track {
		track = "--track"
	}

	_, err := g.output(ctx, "--git-dir="+gitDir, "worktree", "add", "--quiet", track, "-b", branch, "--", worktreeDir, opt.StartPoint)
	return err
}

func (g *Git) RemoveWorktree(ctx context.Context, gitDir string, worktreeDir string, opt git.RemoveWorktreeOpt) error {
	args := []string{"--git-dir=" + gitDir, "worktree", "remove"}
	if opt.Force {
		args = append(args, "--force")
	}
	args = append(args, "--", worktreeDir)

	_, err := g.output(ctx, args...)
	return err
}

func (g *Git) Worktrees(ctx context.Context, gitDir string) ([]git.Worktree, error) {
	// -z terminates each attribute with NUL and each worktree with an extra NUL, so that a path may
	// have any character.
	out, err := g.output(ctx, "--git-dir="+gitDir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}

	worktrees := []git.Worktree{}
	wt := git.Worktree{Dir: "", Branch: ""}
	skip := false
	for attr := range strings.SplitSeq(out, "\x00") {
		if attr == "" {
			if wt.Dir != "" && !skip {
				worktrees = append(worktrees, wt)
			}
			wt, skip = git.Worktree{Dir: "", Branch: ""}, false
			continue
		}

		key, value, _ := strings.Cut(attr, " ")
		switch key {
		case "worktree":
			wt.Dir = value
		case "branch":
			wt.Branch = strings.TrimPrefix(value, branchRefPrefix)
		case "bare", "prunable":
			skip = true
		}
	}

	return worktrees, nil
}
