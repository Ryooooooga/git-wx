//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/github"
)

const (
	gitConfigKeyRootDir git.ConfigKey = "wx.root"
	gitConfigKeyUser    git.ConfigKey = "wx.user"
)

const (
	defaultRootDir string = "dev"
	defaultBranch  string = "main"
)

type Config interface {
	RootDir(ctx context.Context) (string, error)
	User(ctx context.Context) (string, error)
	DefaultBranch(ctx context.Context) (string, error)
}

var _ Config = (*RealConfig)(nil)

type RealConfig struct {
	git    git.Git
	github github.GitHub
}

func NewConfig(
	git git.Git,
	github github.GitHub,
) *RealConfig {
	return &RealConfig{
		git:    git,
		github: github,
	}
}

func (c *RealConfig) RootDir(ctx context.Context) (string, error) {
	root, err := c.git.GlobalConfig(ctx, gitConfigKeyRootDir, git.ConfigTypePath)
	if err != nil {
		return "", fmt.Errorf("failed to get root directory from git config: %w", err)
	}
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to determine the home directory: %w", err)
		}

		root = filepath.Join(home, defaultRootDir)
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("failed to make %s absolute: %w", root, err)
	}

	return abs, nil
}

func (c *RealConfig) User(ctx context.Context) (string, error) {
	user, err := c.git.GlobalConfig(ctx, gitConfigKeyUser, git.ConfigTypeString)
	if err != nil {
		return "", fmt.Errorf("failed to get user from git config: %w", err)
	}
	if user != "" {
		return user, nil
	}

	user, err = c.github.UserLogin(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get user from git config or GitHub API: %w", err)
	}

	return user, nil
}

func (c *RealConfig) DefaultBranch(ctx context.Context) (string, error) {
	branch, err := c.git.GlobalConfig(ctx, git.ConfigKeyInitDefaultBranch, git.ConfigTypeString)
	if err != nil {
		return "", err
	}
	if branch != "" {
		return branch, nil
	}
	return defaultBranch, nil
}
