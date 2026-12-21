package mars

import (
	"context"
	"log/slog"

	"github.com/lukmanhafidz/testgen/examples/aggregate/repositories"
)

type HostMarsInterface interface {
	SetStatus(ctx context.Context, id string) error
}

type marsHost struct {
	logger *slog.Logger
	repo   repositories.Repository
}

func InitiateMarsHostInterface(l *slog.Logger, repo repositories.Repository) HostMarsInterface {
	return &marsHost{
		logger: l,
		repo:   repo,
	}
}

func (m *marsHost) SetStatus(ctx context.Context, id string) error {
	return nil
}
