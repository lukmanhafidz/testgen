package repositories

import (
	"log/slog"

	"github.com/lukmanhafidz/testgen/examples/aggregate/repositories/postgre"
	"github.com/lukmanhafidz/testgen/examples/aggregate/repositories/redis"
)

type Repository interface {
	GetPostgre() postgre.PostgreRepository
	GetRedis() redis.RedisRepository
}

type repository struct {
	postgre postgre.PostgreRepository
	redis   redis.RedisRepository
	logger  *slog.Logger
}

func InitializeRepository(p postgre.PostgreRepository, r redis.RedisRepository, l *slog.Logger) Repository {
	return &repository{
		postgre: p,
		redis:   r,
		logger:  l,
	}
}

func (r *repository) GetPostgre() postgre.PostgreRepository { return r.postgre }
func (r *repository) GetRedis() redis.RedisRepository       { return r.redis }
