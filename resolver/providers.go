package resolver

import (
	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
)

// ProviderSpec defines how a well-known dependency type is constructed in generated tests.
type ProviderSpec struct {
	IsGormDB bool
	Expr     func(cfg models.GenConfig, file *jen.File) jen.Code
}

var builtinProviders = map[string]ProviderSpec{
	"*gorm.io/gorm.DB": {
		IsGormDB: true,
		Expr: func(cfg models.GenConfig, file *jen.File) jen.Code {
			file.ImportName(cfg.TestHelperPath, "testhelper")
			return jen.Qual(cfg.TestHelperPath, "MockDBConn").Params(jen.Nil(), jen.False(), jen.False())
		},
	},
	"github.com/rs/zerolog.Logger": {
		Expr: func(cfg models.GenConfig, file *jen.File) jen.Code {
			file.ImportName("github.com/rs/zerolog", "zerolog")
			return jen.Qual("github.com/rs/zerolog", "Nop").Params()
		},
	},
	"*log/slog.Logger": {
		Expr: func(cfg models.GenConfig, file *jen.File) jen.Code {
			file.ImportName("log/slog", "slog")
			return jen.Qual("log/slog", "Default").Params()
		},
	},
	"context.Context": {
		Expr: func(cfg models.GenConfig, file *jen.File) jen.Code {
			return jen.Qual("context", "Background").Params()
		},
	},
}

// LookupProvider returns the built-in provider specification for a canonical TypeKey.
func LookupProvider(typeKey string) (ProviderSpec, bool) {
	spec, ok := builtinProviders[typeKey]
	return spec, ok
}
