//go:generate go tool mockgen -source=$GOFILE -destination=mock/mock_$GOFILE -package=mock$GOPACKAGE
package github

import (
	"context"
)

type GitHub interface {
	UserLogin(ctx context.Context) (string, error)
}
