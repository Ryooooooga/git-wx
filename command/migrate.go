package command

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ryooooooga/git-wx/config"
	"github.com/Ryooooooga/git-wx/git"
	"github.com/Ryooooooga/git-wx/repositories"
	"github.com/Ryooooooga/git-wx/tmux"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

// migratingSuffix is appended to the directory of a repository that is migrated in place, while
// its files are moved out of it.
const migratingSuffix string = ".wx-migrating"

type MigrateCommand struct {
	log    *slog.Logger
	config config.Config
	git    git.Git
	tmux   tmux.Tmux
}

func NewMigrateCommand(
	log *slog.Logger,
	config config.Config,
	git git.Git,
	tmux tmux.Tmux,
) *MigrateCommand {
	return &MigrateCommand{
		log:    log,
		config: config,
		git:    git,
		tmux:   tmux,
	}
}

// RunMigrate moves the non-bare repository at dir, or of the current directory without dir, to
// the project directory that the URL of its origin names: its .git directory becomes the bare
// repository, and its files, with their changes, the worktree of the branch checked out. dir is
// removed. If it fails, it moves everything back.
func (c *MigrateCommand) RunMigrate(ctx context.Context, dirOpt opt.Opt[string], session SessionMode) error {
	rootDir, err := c.config.RootDir(ctx)
	if err != nil {
		return err
	}

	dir, ok := dirOpt.Unwrap()
	if !ok {
		dir, err = c.git.TopLevel(ctx, ".")
		if err != nil {
			return fmt.Errorf("the current directory is not in a non-bare repository: %w", err)
		}
	}

	srcDir, err := resolveDir(dir)
	if err != nil {
		return err
	}
	gitDir := filepath.Join(srcDir, ".git")
	if err := checkMigratable(srcDir, gitDir); err != nil {
		return err
	}

	remoteURL, err := c.git.RemoteURL(ctx, gitDir, git.RemoteOrigin)
	if err != nil {
		return fmt.Errorf("failed to get the URL of %s of %s: %w", git.RemoteOrigin, srcDir, err)
	}
	repo, err := repositories.Parse(rootDir, remoteURL, func() (string, error) {
		return "", fmt.Errorf("the URL of %s has no user: %s", git.RemoteOrigin, remoteURL)
	})
	if err != nil {
		return err
	}

	branch, err := c.git.HeadBranch(ctx, gitDir)
	if err != nil {
		return fmt.Errorf("HEAD of %s must be on a branch: %w", srcDir, err)
	}
	exists, err := c.git.BranchExists(ctx, gitDir, branch)
	if err != nil {
		return err
	}

	m := &migration{log: c.log, git: c.git, repo: repo, branch: branch, srcDir: srcDir, undos: nil}
	if err := m.run(ctx, exists); err != nil {
		if undoErr := m.undo(); undoErr != nil {
			return fmt.Errorf("%w; and failed to undo the migration, the files may be left in %s: %w", err, repo.ProjectDir, undoErr)
		}
		return err
	}

	worktreeDir := repo.WorktreeDir(branch)
	c.log.InfoContext(ctx, worktreeDir)

	if err := OpenSession(ctx, c.tmux, repo, branch, session); err != nil {
		c.log.WarnContext(ctx, "failed to open the session", slog.Any("err", err))
	}

	return nil
}

// resolveDir returns dir as an absolute path with symlinks resolved.
func resolveDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("failed to make %s absolute: %w", dir, err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("failed to resolve %s: %w", dir, err)
	}

	return resolved, nil
}

// checkMigratable fails unless srcDir is the top directory of a non-bare repository whose git
// directory gitDir can be moved: one without linked worktrees or submodules, whose paths to it
// would break.
func checkMigratable(srcDir string, gitDir string) error {
	info, err := os.Stat(gitDir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not the top directory of a non-bare repository with its .git directory", srcDir)
	}

	if entries, err := os.ReadDir(filepath.Join(gitDir, "worktrees")); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s has linked worktrees: remove them first", srcDir)
	}
	if entries, err := os.ReadDir(filepath.Join(gitDir, "modules")); err == nil && len(entries) > 0 {
		return fmt.Errorf("%s has submodules, which cannot be migrated", srcDir)
	}

	return nil
}

// migration moves a repository step by step, remembering how to undo each step.
type migration struct {
	log    *slog.Logger
	git    git.Git
	repo   *repositories.Repository
	branch string
	srcDir string
	undos  []func() error
}

func (m *migration) done(undo func() error) {
	m.undos = append(m.undos, undo)
}

// undo undoes the steps done, last first. It stops at the first step it fails to undo, as undoing
// the earlier ones, such as removing the project directory, would lose the files left there.
func (m *migration) undo() error {
	for i := len(m.undos) - 1; i >= 0; i-- {
		if err := m.undos[i](); err != nil {
			return err
		}
	}
	return nil
}

func (m *migration) run(ctx context.Context, branchExists bool) error {
	projectDir := m.repo.ProjectDir
	bareDir := m.repo.BareDir()
	worktreeDir := m.repo.WorktreeDir(m.branch)

	if err := m.vacateProjectDir(); err != nil {
		return err
	}

	// The project directory is created, with its missing parents.
	createdDirs := missingDirs(projectDir)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		removeEmptyDirs(createdDirs)
		return fmt.Errorf("failed to create %s: %w", projectDir, err)
	}
	m.done(func() error {
		// Left are what git created in it, with none of the files of the repository.
		if err := os.RemoveAll(projectDir); err != nil {
			return err
		}
		// createdDirs begins with the project directory, which is removed already.
		removeEmptyDirs(createdDirs[1:])
		return nil
	})

	if err := m.rename(filepath.Join(m.srcDir, ".git"), bareDir); err != nil {
		return err
	}

	if err := m.git.SetLocalConfig(ctx, bareDir, git.ConfigKeyCoreBare, "true"); err != nil {
		return err
	}
	// Undo even after ctx is canceled, such as by an interrupt.
	m.done(func() error {
		return m.git.SetLocalConfig(context.WithoutCancel(ctx), bareDir, git.ConfigKeyCoreBare, "false")
	})

	// The worktree is not checked out: the files of the repository, with their changes, are moved
	// into it instead.
	err := m.git.AddWorktree(ctx, bareDir, m.branch, worktreeDir, git.AddWorktreeOpt{
		Orphan:     !branchExists,
		NoCheckout: branchExists,
	})
	if err != nil {
		return err
	}
	m.done(func() error {
		// The worktree itself goes with the project directory.
		return os.RemoveAll(filepath.Join(bareDir, "worktrees"))
	})

	entries, err := os.ReadDir(m.srcDir)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", m.srcDir, err)
	}
	for _, entry := range entries {
		if err := m.rename(filepath.Join(m.srcDir, entry.Name()), filepath.Join(worktreeDir, entry.Name())); err != nil {
			return err
		}
	}

	// The index of the repository keeps what is staged and the stats of the files.
	if err := m.moveIndex(ctx, bareDir, worktreeDir); err != nil {
		return err
	}

	// Past here, the migration is done.
	if err := os.Remove(m.srcDir); err != nil {
		m.log.WarnContext(ctx, "failed to remove the directory of the repository", slog.String("dir", m.srcDir), slog.Any("err", err))
	}

	return nil
}

// vacateProjectDir fails if the project directory exists, unless it is the repository itself, which
// is then renamed so that the project directory can be created in its place.
func (m *migration) vacateProjectDir() error {
	projectDir := m.repo.ProjectDir

	resolved, err := filepath.EvalSymlinks(projectDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to resolve %s: %w", projectDir, err)
	}
	if resolved != m.srcDir {
		return fmt.Errorf("%s already exists", projectDir)
	}

	// The repository is in its project directory, as ghq places it under the same root.
	tmpDir := strings.TrimSuffix(m.srcDir, string(filepath.Separator)) + migratingSuffix
	if _, err := os.Lstat(tmpDir); err == nil {
		return fmt.Errorf("%s already exists", tmpDir)
	}
	if err := m.rename(m.srcDir, tmpDir); err != nil {
		return err
	}
	m.srcDir = tmpDir

	return nil
}

// moveIndex moves the index of the repository, if any, into the git directory of the worktree.
func (m *migration) moveIndex(ctx context.Context, bareDir string, worktreeDir string) error {
	index := filepath.Join(bareDir, "index")
	if _, err := os.Lstat(index); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	worktreeGitDir, err := m.git.GitDir(ctx, worktreeDir)
	if err != nil {
		return err
	}

	return m.rename(index, filepath.Join(worktreeGitDir, "index"))
}

// rename renames src to dst, which must not exist, and remembers to rename it back.
func (m *migration) rename(src string, dst string) error {
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("failed to move %s: %s already exists", src, dst)
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("failed to move %s: %w", src, err)
	}
	m.done(func() error {
		if _, err := os.Lstat(src); err == nil {
			return fmt.Errorf("failed to move %s back: %s already exists", dst, src)
		}
		if err := os.Rename(dst, src); err != nil {
			return fmt.Errorf("failed to move %s back: %w", dst, err)
		}
		return nil
	})

	return nil
}
