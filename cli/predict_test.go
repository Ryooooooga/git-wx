package cli_test

import (
	"testing"

	"github.com/posener/complete"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/Ryooooooga/git-wx/cli"
	mockcli "github.com/Ryooooooga/git-wx/cli/mock"
)

func TestPredictors(t *testing.T) {
	t.Parallel()

	worktrees := []string{"feature/foo", "main"}
	branches := []string{"feature/bar", "old"}

	tests := []struct {
		name      string
		predictor string
		args      complete.Args
		expect    func(c *mockcli.MockCompleter, a complete.Args)
		want      []string
	}{
		{
			name:      "repositories with what is typed",
			predictor: "repository",
			args:      complete.Args{All: []string{"user/"}, Completed: []string{}, Last: "user/", LastCompleted: ""},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteRepositories(gomock.Any(), "user/").Return([]string{"user/project"}, nil)
			},
			want: []string{"user/project"},
		},
		{
			name:      "worktrees",
			predictor: "worktree",
			args:      complete.Args{All: []string{""}, Completed: []string{}, Last: "", LastCompleted: ""},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteWorktrees(gomock.Any()).Return(worktrees, nil)
			},
			want: worktrees,
		},
		{
			name:      "branches",
			predictor: "branch",
			args:      complete.Args{All: []string{""}, Completed: []string{}, Last: "", LastCompleted: ""},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteBranches(gomock.Any()).Return(branches, nil)
			},
			want: branches,
		},
		{
			name:      "switch without --create",
			predictor: "switch",
			args:      complete.Args{All: []string{"-s", "detach", ""}, Completed: []string{"-s", "detach"}, Last: "", LastCompleted: "detach"},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteWorktrees(gomock.Any()).Return(worktrees, nil)
			},
			want: worktrees,
		},
		{
			name:      "switch with --create",
			predictor: "switch",
			args:      complete.Args{All: []string{"--create", ""}, Completed: []string{"--create"}, Last: "", LastCompleted: "--create"},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteBranches(gomock.Any()).Return(branches, nil)
			},
			want: branches,
		},
		{
			name:      "switch with -c among short flags",
			predictor: "switch",
			args:      complete.Args{All: []string{"-sc", ""}, Completed: []string{"-sc"}, Last: "", LastCompleted: "-sc"},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteBranches(gomock.Any()).Return(branches, nil)
			},
			want: branches,
		},
		{
			name:      "nothing when the completer fails",
			predictor: "worktree",
			args:      complete.Args{All: []string{""}, Completed: []string{}, Last: "", LastCompleted: ""},
			expect: func(c *mockcli.MockCompleter, _ complete.Args) {
				c.EXPECT().CompleteWorktrees(gomock.Any()).Return(nil, assert.AnError)
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := mockcli.NewMockCompleter(gomock.NewController(t))
			tt.expect(c, tt.args)

			got := cli.Predictors(t.Context(), c)[tt.predictor].Predict(tt.args)
			assert.Equal(t, tt.want, got)
		})
	}
}
