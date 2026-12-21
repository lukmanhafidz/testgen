package postgre

import "context"

type PostgreRepository interface {
	Ping(ctx context.Context) error
}
