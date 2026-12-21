package usecase

import (
	"context"
	"log/slog"

	"github.com/lukmanhafidz/testgen/examples/aggregate/configs"
	"github.com/lukmanhafidz/testgen/examples/aggregate/hosts"
	"github.com/lukmanhafidz/testgen/examples/aggregate/repositories"
)

type Usecase interface {
	HealthCheck(ctx context.Context) error
}

type usecase struct {
	Repo   repositories.Repository
	Logs   *slog.Logger
	Host   hosts.Host
	Config configs.Config
}

func InitializeV1Usecase(
	repo repositories.Repository,
	l *slog.Logger,
	h hosts.Host,
	c configs.Config,
) Usecase {
	return &usecase{
		Repo:   repo,
		Logs:   l,
		Host:   h,
		Config: c,
	}
}
