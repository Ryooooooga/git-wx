package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/cli"
	mockcli "github.com/Ryooooooga/git-wx/cli/mock"
	"github.com/Ryooooooga/git-wx/command"
	"github.com/Ryooooooga/git-wx/utils/opt"
)

const (
	testCmd     string = "git-wx"
	testVersion string = "test"
)

func TestRun(t *testing.T) {
	t.Parallel()

	type initCall struct {
		repository string
		ssh        bool
		session    command.SessionMode
	}

	type cloneCall struct {
		repository string
		ssh        bool
		session    command.SessionMode
	}

	type openCall struct {
		repository string
		session    command.SessionMode
	}

	type addCall struct {
		branch  string
		session command.SessionMode
	}

	type removeCall struct {
		branch opt.Opt[string]
		opt    command.RemoveOpt
	}

	type switchCall struct {
		branch  string
		create  bool
		session command.SessionMode
	}

	type listCall struct {
		fullPath bool
	}

	type migrateCall struct {
		dir     opt.Opt[string]
		session command.SessionMode
	}

	tests := []struct {
		name     string
		args     []string
		init     *initCall
		clone    *cloneCall
		open     *openCall
		add      *addCall
		remove   *removeCall
		switchTo *switchCall
		list     *listCall
		migrate  *migrateCall
	}{
		{
			name:     "init with defaults",
			args:     []string{"init", "foo"},
			init:     &initCall{repository: "foo", ssh: false, session: command.SessionModeAttach},
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "init with long flags",
			args:     []string{"init", "--ssh", "--session=detach", "user/project"},
			init:     &initCall{repository: "user/project", ssh: true, session: command.SessionModeDetach},
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "init with short flags",
			args:     []string{"init", "-p", "-s", "none", "github.com/user/project"},
			init:     &initCall{repository: "github.com/user/project", ssh: true, session: command.SessionModeNone},
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "clone with defaults",
			args:     []string{"clone", "https://github.com/user/project.git"},
			init:     nil,
			clone:    &cloneCall{repository: "https://github.com/user/project.git", ssh: false, session: command.SessionModeAttach},
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "clone with flags",
			args:     []string{"clone", "-p", "--session", "detach", "user/project"},
			init:     nil,
			clone:    &cloneCall{repository: "user/project", ssh: true, session: command.SessionModeDetach},
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "open with defaults",
			args:     []string{"open", "user/project"},
			init:     nil,
			clone:    nil,
			open:     &openCall{repository: "user/project", session: command.SessionModeAttach},
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "open with a long flag",
			args:     []string{"open", "--session=detach", "project"},
			init:     nil,
			clone:    nil,
			open:     &openCall{repository: "project", session: command.SessionModeDetach},
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "open with a short flag",
			args:     []string{"open", "-s", "none", "https://github.com/user/project"},
			init:     nil,
			clone:    nil,
			open:     &openCall{repository: "https://github.com/user/project", session: command.SessionModeNone},
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "add with defaults",
			args:     []string{"add", "feature/foo"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      &addCall{branch: "feature/foo", session: command.SessionModeAttach},
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "add with a long flag",
			args:     []string{"add", "--session=detach", "feature"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      &addCall{branch: "feature", session: command.SessionModeDetach},
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "add with a short flag",
			args:     []string{"add", "-s", "none", "v1.2"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      &addCall{branch: "v1.2", session: command.SessionModeNone},
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "remove with defaults",
			args:     []string{"remove", "feature/foo"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.Some("feature/foo"), opt: command.RemoveOpt{Force: false, DeleteBranch: false}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "remove with a long flag",
			args:     []string{"remove", "--force", "feature"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.Some("feature"), opt: command.RemoveOpt{Force: true, DeleteBranch: false}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "rm with a short flag",
			args:     []string{"rm", "-f", "v1.2"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.Some("v1.2"), opt: command.RemoveOpt{Force: true, DeleteBranch: false}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "remove with --delete-branch",
			args:     []string{"remove", "--delete-branch", "feature"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.Some("feature"), opt: command.RemoveOpt{Force: false, DeleteBranch: true}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "rm with combined short flags",
			args:     []string{"rm", "-df", "feature"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.Some("feature"), opt: command.RemoveOpt{Force: true, DeleteBranch: true}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "remove without a branch",
			args:     []string{"remove", "-d"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   &removeCall{branch: opt.None[string](), opt: command.RemoveOpt{Force: false, DeleteBranch: true}},
			switchTo: nil,
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "list with defaults",
			args:     []string{"list"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     &listCall{fullPath: false},
			migrate:  nil,
		},
		{
			name:     "list with a long flag",
			args:     []string{"list", "--full-path"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     &listCall{fullPath: true},
			migrate:  nil,
		},
		{
			name:     "list with a short flag",
			args:     []string{"list", "-p"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     &listCall{fullPath: true},
			migrate:  nil,
		},
		{
			name:     "switch with defaults",
			args:     []string{"switch", "feature/foo"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: &switchCall{branch: "feature/foo", create: false, session: command.SessionModeAttach},
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "switch with long flags",
			args:     []string{"switch", "--create", "--session=detach", "feature"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: &switchCall{branch: "feature", create: true, session: command.SessionModeDetach},
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "switch with short flags",
			args:     []string{"switch", "-c", "-s", "detach", "v1.2"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: &switchCall{branch: "v1.2", create: true, session: command.SessionModeDetach},
			list:     nil,
			migrate:  nil,
		},
		{
			name:     "migrate with defaults",
			args:     []string{"migrate", "../repo"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  &migrateCall{dir: opt.Some("../repo"), session: command.SessionModeAttach},
		},
		{
			name:     "migrate without a directory",
			args:     []string{"migrate"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  &migrateCall{dir: opt.None[string](), session: command.SessionModeAttach},
		},
		{
			name:     "migrate with a session mode",
			args:     []string{"migrate", "-s", "none", "repo"},
			init:     nil,
			clone:    nil,
			open:     nil,
			add:      nil,
			remove:   nil,
			switchTo: nil,
			list:     nil,
			migrate:  &migrateCall{dir: opt.Some("repo"), session: command.SessionModeNone},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()

			ctrl := gomock.NewController(t)
			runner := mockcli.NewMockCommandRunner(ctrl)

			if c := tt.init; c != nil {
				runner.EXPECT().
					RunInit(ctx, c.repository, c.ssh, c.session).
					Return(nil)
			}
			if c := tt.clone; c != nil {
				runner.EXPECT().
					RunClone(ctx, c.repository, c.ssh, c.session).
					Return(nil)
			}

			if c := tt.open; c != nil {
				runner.EXPECT().
					RunOpen(ctx, c.repository, c.session).
					Return(nil)
			}
			if c := tt.add; c != nil {
				runner.EXPECT().
					RunAdd(ctx, c.branch, c.session).
					Return(nil)
			}
			if c := tt.remove; c != nil {
				runner.EXPECT().
					RunRemove(ctx, c.branch, c.opt).
					Return(nil)
			}

			if c := tt.switchTo; c != nil {
				runner.EXPECT().
					RunSwitch(ctx, c.branch, c.create, c.session).
					Return(nil)
			}
			if c := tt.list; c != nil {
				runner.EXPECT().
					RunList(ctx, c.fullPath).
					Return(nil)
			}
			if c := tt.migrate; c != nil {
				runner.EXPECT().
					RunMigrate(ctx, c.dir, c.session).
					Return(nil)
			}

			args := append([]string{testCmd}, tt.args...)

			err := cli.Run(ctx, runner, mockcli.NewMockCompleter(ctrl), args, testVersion)
			require.NoError(t, err)
		})
	}
}

func TestRunReturnsCommandError(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	ctrl := gomock.NewController(t)
	runner := mockcli.NewMockCommandRunner(ctrl)
	wantErr := assert.AnError

	runner.EXPECT().
		RunClone(ctx, "foo", false, command.SessionModeAttach).
		Return(wantErr)

	err := cli.Run(ctx, runner, mockcli.NewMockCompleter(ctrl), []string{testCmd, "clone", "foo"}, "test")
	require.ErrorIs(t, err, wantErr)
}
