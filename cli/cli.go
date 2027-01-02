//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package cli

import (
	"context"

	"github.com/alecthomas/kong"
	kongcompletion "github.com/jotaen/kong-completion"

	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

type CommandRunner interface {
	RunInit(ctx context.Context, repository string, ssh bool, session command.SessionMode) error
	RunClone(ctx context.Context, repository string, ssh bool, session command.SessionMode) error
	RunOpen(ctx context.Context, repository string, session command.SessionMode) error
	RunAdd(ctx context.Context, branch string, session command.SessionMode) error
	RunRemove(ctx context.Context, branch opt.Opt[string], opt command.RemoveOpt) error
	RunList(ctx context.Context, fullPath bool) error
	RunSwitch(ctx context.Context, branch string, create bool, session command.SessionMode) error
	RunMigrate(ctx context.Context, dir opt.Opt[string], session command.SessionMode) error
}

const name string = "git-wx"

type CLI struct {
	Version kong.VersionFlag `short:"v" help:"Print version information"`

	Init       initCmd       `cmd:"" help:"Create a new bare repository and a worktree for the default branch"`
	Clone      cloneCmd      `cmd:"" help:"Clone a repository as bare and add a worktree for the default branch"`
	Open       openCmd       `cmd:"" help:"Open a repository in its tmux session with a window for each worktree"`
	Add        addCmd        `cmd:"" help:"Add a worktree for a branch to the repository of the current directory"`
	Remove     removeCmd     `cmd:"" aliases:"rm" help:"Remove the worktree of a branch from the repository of the current directory and close its tmux windows"`
	Switch     switchCmd     `cmd:"" help:"Switch to the tmux window of a worktree of the repository of the current directory"`
	Migrate    migrateCmd    `cmd:"" help:"Move a non-bare repository to the root as a bare repository and a worktree for its branch"`
	List       listCmd       `cmd:"" help:"List the repositories"`
	Completion completionCmd `cmd:"" help:"Print shell code that registers the completion of git-wx and git wx"`
}

type initCmd struct {
	repositoryArgs `embed:""`
}

func (c *initCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	return cmd.RunInit(ctx, c.Repository, c.SSH, session)
}

type cloneCmd struct {
	repositoryArgs `embed:""`
}

func (c *cloneCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	return cmd.RunClone(ctx, c.Repository, c.SSH, session)
}

type openCmd struct {
	Repository string `arg:"" completion-predictor:"repository" help:"<url> | <host>/<user>/<project> | <user>/<project> | <project>: the local repository whose name is it or, if only one does, ends with it"`
	Session    string `short:"s" enum:"attach,detach,none" default:"attach" help:"What to do with the tmux session: create it or add the missing windows, and attach to it (attach), do so without attaching (detach), or do neither (none)"`
}

func (c *openCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	return cmd.RunOpen(ctx, c.Repository, session)
}

type addCmd struct {
	Branch  string `arg:"" completion-predictor:"branch" help:"The branch: a local one, else a new one tracking origin/<branch>, else a new one from the HEAD of the current worktree, or of the default branch outside worktrees"`
	Session string `short:"s" enum:"attach,detach,none" default:"attach" help:"What to do with the tmux window: add it to the repository's session, creating the session if needed, and attach to it (attach), add it without attaching (detach), or do not add one (none)"`
}

func (c *addCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	return cmd.RunAdd(ctx, c.Branch, session)
}

type removeCmd struct {
	Branch       string `arg:"" optional:"" completion-predictor:"worktree" help:"The branch whose worktree to remove (default: the worktree of the current directory)"`
	Force        bool   `short:"f" help:"Remove the worktree even if it has uncommitted changes or untracked files, and with --delete-branch, the branch even if it is not merged"`
	DeleteBranch bool   `short:"d" help:"Delete the branch as well, if it is merged into its upstream or the default branch"`
}

func (c *removeCmd) Run(ctx context.Context, cmd CommandRunner) error {
	branch := opt.None[string]()
	if c.Branch != "" {
		branch = opt.Some(c.Branch)
	}

	return cmd.RunRemove(ctx, branch, command.RemoveOpt{
		Force:        c.Force,
		DeleteBranch: c.DeleteBranch,
	})
}

type switchCmd struct {
	Branch  string `arg:"" completion-predictor:"switch" help:"The branch whose worktree to switch to"`
	Create  bool   `short:"c" help:"Add the worktree first, as add does"`
	Session string `short:"s" enum:"attach,detach" default:"attach" help:"Whether to attach to the session after selecting the window: open the session and the missing windows as open does, select the window and attach to the session (attach), or only select it (detach)"`
}

func (c *switchCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	return cmd.RunSwitch(ctx, c.Branch, c.Create, session)
}

type migrateCmd struct {
	Dir     string `arg:"" optional:"" completion-predictor:"dir" help:"The top directory of a non-bare repository, to move to the project directory that the URL of its origin names (default: the repository of the current directory)"`
	Session string `short:"s" enum:"attach,detach,none" default:"attach" help:"What to do with the tmux session: create it if needed and attach to it (attach), create it if needed without attaching (detach), or do not create one (none)"`
}

func (c *migrateCmd) Run(ctx context.Context, cmd CommandRunner) error {
	session, err := command.ParseSessionMode(c.Session)
	if err != nil {
		return err
	}

	dir := opt.None[string]()
	if c.Dir != "" {
		dir = opt.Some(c.Dir)
	}

	return cmd.RunMigrate(ctx, dir, session)
}

type listCmd struct {
	FullPath bool `short:"p" help:"Print the absolute paths instead of <host>/<user>/<project>"`
}

func (c *listCmd) Run(ctx context.Context, cmd CommandRunner) error {
	return cmd.RunList(ctx, c.FullPath)
}

// repositoryArgs are the arguments shared by the commands that create a repository.
type repositoryArgs struct {
	Repository string `arg:"" help:"<url> | <host>/<user>/<project> | <user>/<project> | <project>"`
	SSH        bool   `short:"p" name:"ssh" help:"Use an SSH URL (ssh://git@<host>/<user>/<project>.git) for shorthand repositories"`
	Session    string `short:"s" enum:"attach,detach,none" default:"attach" help:"What to do with the tmux session: create it if needed and attach to it (attach), create it if needed without attaching (detach), or do not create one (none)"`
}

func Run(ctx context.Context, cmd CommandRunner, completer Completer, args []string, version string) error {
	var cli CLI
	parser, err := kong.New(
		&cli,
		kong.Name(name),
		kong.Description("Manage git repositories with a bare repo and worktrees, opened as tmux sessions"),
		kong.Vars{"version": version},
		kong.UsageOnError(),
	)
	if err != nil {
		return err
	}

	// With COMP_LINE set, this prints the candidates and exits.
	kongcompletion.Register(parser, kongcompletion.WithPredictors(predictors(ctx, completer)))

	kongCtx, err := parser.Parse(args[1:])
	parser.FatalIfErrorf(err)

	kongCtx.BindTo(ctx, (*context.Context)(nil))
	kongCtx.BindTo(cmd, (*CommandRunner)(nil))

	if err := kongCtx.Run(); err != nil {
		return err
	}

	return nil
}
