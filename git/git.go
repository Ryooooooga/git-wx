//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package git

import (
	"context"
	"fmt"

	"github.com/Ryooooooga/git-wx/utils/opt"
)

type Git interface {
	Init(ctx context.Context, gitDir string, opt InitOpt) error
	Clone(ctx context.Context, url string, gitDir string, opt CloneOpt) error

	GlobalConfig(ctx context.Context, key ConfigKey, typ ConfigType) (string, error)
	SetLocalConfig(ctx context.Context, gitDir string, key ConfigKey, value string) error

	AddRemote(ctx context.Context, gitDir string, name string, url string) error
	// RemoteURL returns the URL of remote.
	RemoteURL(ctx context.Context, gitDir string, remote string) (string, error)
	Fetch(ctx context.Context, gitDir string, remote string) error

	// HeadCommit returns the commit HEAD of the worktree at worktreeDir points to, or false if HEAD
	// is an unborn branch.
	HeadCommit(ctx context.Context, worktreeDir string) (string, bool, error)
	// HeadBranch returns the branch HEAD points to, which may not exist yet.
	HeadBranch(ctx context.Context, gitDir string) (string, error)
	// GitDir returns the absolute path of the git directory of the worktree at worktreeDir, which is
	// under the git directory of the repository for a linked worktree.
	GitDir(ctx context.Context, worktreeDir string) (string, error)
	// TopLevel returns the absolute path of the top directory of the worktree that dir is in.
	TopLevel(ctx context.Context, dir string) (string, error)
	LocalBranches(ctx context.Context, gitDir string) ([]string, error)
	// RemoteBranches returns the remote-tracking branches of remote, without the remote name and
	// its HEAD, such as main for origin/main.
	RemoteBranches(ctx context.Context, gitDir string, remote string) ([]string, error)
	BranchExists(ctx context.Context, gitDir string, branch string) (bool, error)
	RemoteBranchExists(ctx context.Context, gitDir string, remote string, branch string) (bool, error)
	// DeleteBranch deletes branch, which must be merged into its upstream or HEAD unless opt.Force.
	DeleteBranch(ctx context.Context, gitDir string, branch string, opt DeleteBranchOpt) error
	// SetUpstream sets upstream, such as origin/main, as the upstream of branch.
	SetUpstream(ctx context.Context, gitDir string, branch string, upstream string) error

	AddWorktree(ctx context.Context, gitDir string, worktree string, worktreeDir string, opt AddWorktreeOpt) error
	// AddWorktreeNewBranch creates branch from opt.StartPoint and adds a worktree of it at worktreeDir.
	AddWorktreeNewBranch(ctx context.Context, gitDir string, branch string, worktreeDir string, opt NewBranchOpt) error
	// Worktrees returns the worktrees of the repository, without the bare repository itself and
	// those whose directory is missing.
	Worktrees(ctx context.Context, gitDir string) ([]Worktree, error)
	// RemoveWorktree removes the worktree at worktreeDir, and the directory with it.
	RemoveWorktree(ctx context.Context, gitDir string, worktreeDir string, opt RemoveWorktreeOpt) error
}

type InitOpt struct {
	DefaultBranch opt.Opt[string]
	Bare          bool
}

type CloneOpt struct {
	Bare bool
}

type AddWorktreeOpt struct {
	Orphan bool
	// NoCheckout registers the worktree without checking out its files nor filling its index.
	NoCheckout bool
}

type NewBranchOpt struct {
	// StartPoint is the commit the branch starts at, such as origin/main.
	StartPoint string
	// Track sets StartPoint, which must then be a remote-tracking branch, as the upstream of the branch.
	Track bool
}

type Worktree struct {
	Dir string
	// Branch is the branch checked out in the worktree, or empty if its HEAD is detached.
	Branch string
}

type DeleteBranchOpt struct {
	// Force deletes the branch even if it is not merged.
	Force bool
}

type RemoveWorktreeOpt struct {
	// Force removes the worktree even if it has uncommitted changes or untracked files.
	Force bool
}

type ConfigKey string

const (
	ConfigKeyCoreBare          ConfigKey = "core.bare"
	ConfigKeyInitDefaultBranch ConfigKey = "init.defaultBranch"
)

func ConfigKeyRemoteFetch(remote string) ConfigKey {
	return ConfigKey(fmt.Sprintf("remote.%s.fetch", remote))
}

type ConfigType string

const (
	ConfigTypeString ConfigType = "string"
	ConfigTypePath   ConfigType = "path"
)

func ConfigValueFetchRefspec(remote string) string {
	return fmt.Sprintf("+refs/heads/*:refs/remotes/%s/*", remote)
}

const RemoteOrigin string = "origin"

// RemoteBranch returns the name of the remote-tracking branch of branch in remote.
func RemoteBranch(remote string, branch string) string {
	return remote + "/" + branch
}
