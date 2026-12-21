package postgre

import (
	"context"
	"log/slog"

	"gorm.io/gorm"
)

type PostgreRepository interface {
	Ping(ctx context.Context) error
}

type postgreRepository struct {
	db     *gorm.DB
	logger *slog.Logger
}

func InitializePostgreRepository(db *gorm.DB, l *slog.Logger) PostgreRepository {
	return &postgreRepository{
		db:     db,
		logger: l,
	}
}

func (p *postgreRepository) Ping(ctx context.Context) error {
	return nil
}
