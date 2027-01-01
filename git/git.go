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

	AddWorktree(ctx context.Context, gitDir string, worktree string, worktreeDir string, opt AddWorktreeOpt) error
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
}

type ConfigKey string

const (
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
