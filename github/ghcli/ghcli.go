// Package ghcli implements github.GitHub with the gh command.
package ghcli

import (
	"context"
	"errors"
	"strings"

	"github.com/Ryooooooga/git-wx/github"
	"github.com/Ryooooooga/git-wx/utils/execx"
)

const ghCommand string = "gh"

var _ github.GitHub = (*GitHub)(nil)

var errEmptyLogin = errors.New("gh returned an empty user login")

type GitHub struct{}

func New() *GitHub {
	return &GitHub{}
}

// UserLogin returns the login of the user gh is authenticated as.
func (g *GitHub) UserLogin(ctx context.Context) (string, error) {
	out, err := execx.Output(ctx, ghCommand, "api", "user", "--jq", ".login")
	if err != nil {
		return "", err
	}

	login := strings.TrimSpace(out)
	if login == "" {
		return "", errEmptyLogin
	}

	return login, nil
}
