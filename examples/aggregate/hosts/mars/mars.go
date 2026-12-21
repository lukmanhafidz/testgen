package mars

import "context"

type HostMarsInterface interface {
	SetStatus(ctx context.Context, id string) error
}
