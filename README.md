# git-wx

Manage git repositories with a bare repo and worktrees, opened as tmux sessions.

Inspired by [ghq](https://github.com/x-motemen/ghq): repositories are placed under a single root by host, user and project.
Unlike ghq, each repository is a bare repository with one directory per worktree, opened as a tmux session with one window per worktree.

```
~/dev/
└── github.com/
    └── Ryooooooga/
        └── git-wx/
            ├── .bare/         # bare repository
            ├── main/          # worktree of the default branch
            └── feature/foo/   # worktree of `feature/foo`
```

## Requirements

- git >= 2.46 (for `git config get`)
- tmux
- [gh](https://cli.github.com/) (optional, to infer your user name)

## Installation

Download a binary for Linux or macOS from [Releases](https://github.com/Ryooooooga/git-wx/releases), or build it with Go:

```sh
go install github.com/Ryooooooga/git-wx/cmd/git-wx@latest
```

Since the binary is named `git-wx`, it can also be run as `git wx`.

## Usage

Commands that open tmux sessions or windows take `-s` (`--session`):

| Mode | Behavior |
| --- | --- |
| `attach` (default) | Create the session or window if needed and attach to it: `attach-session` from outside tmux, `switch-client` from inside |
| `detach` | Create the session or window without attaching |
| `none` | Do not touch tmux |

Sessions are named after the repository path, with `.` and `:` replaced by `_` since tmux disallows them (`github_com/Ryooooooga/git-wx`). Windows are named after the branch checked out in their worktree.

The paths of created or opened worktrees are logged to stderr.

### `git wx clone [-p] [-s <mode>] <repository>`

Clones a repository as a bare repository into `<root>/<host>/<user>/<project>/.bare`, adds a worktree for its default branch and opens it in a tmux session.

`<repository>` is one of:

| Form | Example |
| --- | --- |
| URL | `https://github.com/Ryooooooga/git-wx`, `ssh://git@github.com/Ryooooooga/git-wx.git`, `git@github.com:Ryooooooga/git-wx.git` |
| `<host>/<user>/<project>` | `github.com/Ryooooooga/git-wx` |
| `<user>/<project>` | `Ryooooooga/git-wx` (host defaults to `github.com`) |
| `<project>` | `git-wx` (user is inferred; see [Configuration](#configuration)) |

Except for URLs, the remote URL is `https://<host>/<user>/<project>`, or `ssh://git@<host>/<user>/<project>.git` with `-p` (`--ssh`).

Only the default branch is kept as a local branch, tracking `origin`. An empty repository gets an orphan worktree. If cloning fails, the project directory is removed.

### `git wx init [-p] [-s <mode>] <repository>`

Creates a new bare repository with `origin` set and an orphan worktree for the branch named after `init.defaultBranch` (default `main`), and opens it in a tmux session. `<repository>` is as for `clone`.

### `git wx migrate [-s <mode>] [<dir>]`

Moves an existing non-bare repository, such as one cloned by ghq, to `<root>/<host>/<user>/<project>` as named by the URL of its `origin`, and opens it in a tmux session:

- its `.git` directory becomes the bare repository `.bare`, with every branch and setting kept, and
- its files become the worktree of the branch checked out, with their staged and unstaged changes and untracked files.

Without `<dir>`, it migrates the repository of the current directory, from its top directory. `<dir>` is then removed. It may also be the project directory itself, when the repository is already under the root. It fails if the project directory exists, if `HEAD` is detached, or if the repository has linked worktrees or submodules. If it fails midway, everything is moved back.

### `git wx open [-s <mode>] <repository>`

Opens a local repository in its tmux session, with a window for each worktree. It does not clone.

- `<repository>` matches the repository path exactly (`github.com/Ryooooooga/git-wx`) or by its last segments (`Ryooooooga/git-wx`, `git-wx`). An ambiguous name is an error listing the candidates. A URL names the repository it points to.
- A new session has the window of the default branch first, then the others by name.
- If the session already exists, windows are added only for worktrees without one.

### `git wx add [-s <mode>] <branch>`

Adds a worktree at `<project>/<branch>` to the repository of the current directory (its project directory or any of its worktrees), after fetching `origin`. The branch is:

1. the existing local branch, or
2. a new branch tracking `origin/<branch>`, or
3. a new branch at the `HEAD` of the worktree you are in, so that branches can be stacked. Outside worktrees, such as in the project directory, it starts at the default branch (`origin/<default>` if it exists).

A window for the worktree is added to the repository's session.

### `git wx remove [-f] [-d] [<branch>]`

Removes the worktree of a branch from the current repository (alias `rm`). Without `<branch>`, it removes the worktree you are in, and closes the windows named after its branch. Parent directories left empty (e.g. `feature/` of `feature/foo`) are removed too. Then closes the tmux windows named after the branch.

- `-f` (`--force`) removes the worktree even if it has changes.
- `-d` (`--delete-branch`) deletes the branch as well if it is merged into its upstream or the default branch, or even if it is not with `-f`.

### `git wx switch [-c] [-s attach|detach] <branch>`

Switches to the window of a worktree of the current repository, opening the session and adding missing windows as `open` does. `-s detach` only selects the window.

`-c` (`--create`) adds the worktree first, as `add` does.

### `git wx list [-p]`

Lists repositories as `<host>/<user>/<project>` to stdout, or as absolute paths with `-p` (`--full-path`). Each line begins with `* ` if the repository's tmux session is open, and with two spaces otherwise:

```
  example.com/user/project
* github.com/Ryooooooga/git-wx
```

## Configuration

Settings are read from the global `git config`.

| Key | Description | Default |
| --- | --- | --- |
| `wx.root` | Root directory of repositories (`~` is expanded) | `~/dev` |
| `wx.user` | User for `<project>` | `gh api user` |
| `init.defaultBranch` | Branch created by `init` | `main` |

```sh
git config --global wx.root ~/src
git config --global wx.user your-name
```

## Shell completion

Completes subcommands and flags, repositories for `open`, directories for `migrate`, worktrees for `remove` and `switch`, and branches without a worktree for `add` and `switch -c`, both as `git-wx` and as `git wx`:

```sh
# ~/.zshrc, after compinit (before it, only `git wx` is completed)
source <(git-wx completion zsh)

# ~/.bashrc, after the completion of git
source <(git-wx completion bash)

# ~/.config/fish/config.fish
git-wx completion fish | source
```

In zsh, the output can also be put in `fpath` as `_git-wx`:

```sh
git-wx completion zsh > ~/.local/share/zsh/completions/_git-wx
```

There, it is loaded only when `git-wx` is first completed, so `git wx` is completed only with the completion of git that comes with zsh, which calls `_git-wx`. The one that comes with git, such as Homebrew's `share/zsh/site-functions/_git`, calls `_git_wx`, which sourcing the output defines. The file can also be sourced, before or after compinit.

## License

[MIT](LICENSE.md)
