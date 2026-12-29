package cli_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/cli"
	mockcli "github.com/Ryooooooga/git-wx/cli/mock"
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
		session    string
	}

	type cloneCall struct {
		repository string
		ssh        bool
		session    string
	}

	tests := []struct {
		name  string
		args  []string
		init  *initCall
		clone *cloneCall
	}{
		{
			name:  "init with defaults",
			args:  []string{"init", "foo"},
			init:  &initCall{repository: "foo", ssh: false, session: "attach"},
			clone: nil,
		},
		{
			name:  "init with long flags",
			args:  []string{"init", "--ssh", "--session=detach", "user/project"},
			init:  &initCall{repository: "user/project", ssh: true, session: "detach"},
			clone: nil,
		},
		{
			name:  "init with short flags",
			args:  []string{"init", "-p", "-s", "none", "github.com/user/project"},
			init:  &initCall{repository: "github.com/user/project", ssh: true, session: "none"},
			clone: nil,
		},
		{
			name:  "clone with defaults",
			args:  []string{"clone", "https://github.com/user/project.git"},
			init:  nil,
			clone: &cloneCall{repository: "https://github.com/user/project.git", ssh: false, session: "attach"},
		},
		{
			name:  "clone with flags",
			args:  []string{"clone", "-p", "--session", "detach", "user/project"},
			init:  nil,
			clone: &cloneCall{repository: "user/project", ssh: true, session: "detach"},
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

			args := append([]string{testCmd}, tt.args...)

			err := cli.Run(ctx, runner, args, testVersion)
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
		RunClone(ctx, "foo", false, "attach").
		Return(wantErr)

	err := cli.Run(ctx, runner, []string{testCmd, "clone", "foo"}, "test")
	require.ErrorIs(t, err, wantErr)
}
