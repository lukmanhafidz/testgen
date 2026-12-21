package redis

import (
	"context"
	"log/slog"
)

type RedisRepository interface {
	Ping(ctx context.Context) error
}

type redisRepository struct {
	logger *slog.Logger
}

func InitializeRedisRepository(l *slog.Logger) RedisRepository {
	return &redisRepository{
		logger: l,
	}
}

func (r *redisRepository) Ping(ctx context.Context) error {
	return nil
}
