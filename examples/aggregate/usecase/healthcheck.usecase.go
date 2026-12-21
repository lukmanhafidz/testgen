package usecase

import "context"

func (u *usecase) HealthCheck(ctx context.Context) error {
	return u.Repo.GetPostgre().Ping(ctx)
}
