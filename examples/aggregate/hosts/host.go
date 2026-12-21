package hosts

import (
	"log/slog"

	"github.com/lukmanhafidz/testgen/examples/aggregate/hosts/mars"
)

type Host struct {
	Mars   mars.HostMarsInterface
	Logger *slog.Logger
}

func InitializeHost(m mars.HostMarsInterface, l *slog.Logger) Host {
	return Host{
		Mars:   m,
		Logger: l,
	}
}
