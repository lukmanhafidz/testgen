package redis

import "context"

type RedisRepository interface {
	Ping(ctx context.Context) error
}
