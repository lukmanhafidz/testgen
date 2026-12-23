package parser

import (
	"path"
	"path/filepath"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
)

// BuildUsecaseTestFile populates usecaseFile with the mocks struct, setup helper, Test* entrypoint, and RunTest.
func BuildUsecaseTestFile(
	cfg models.GenConfig,
	bundle *models.UsecaseBundle,
	repo *models.RepoMetadata,
	resultsFunc []jen.Code,
	usecaseFile *jen.File,
) {
	usecaseFile.Commentf("%s holds mocked dependencies for %s.", bundle.StructName, bundle.InterfaceName)
	usecaseFile.Type().Id(bundle.StructName).Struct(repo.StructFields...).Line()

	setupBody := []jen.Code{
		jen.Id("t").Dot("Helper").Params().Line(),
	}
	if repo.HasGormDB && cfg.ConstantsPath != "" {
		if cfg.ConstantsAlias != "" {
			usecaseFile.ImportAlias(cfg.ConstantsPath, cfg.ConstantsAlias)
		} else {
			usecaseFile.ImportName(cfg.ConstantsPath, path.Base(cfg.ConstantsPath))
		}

		setupBody = append(setupBody,
			jen.Qual(cfg.ConstantsPath, "MODE").Op("=").Qual(cfg.ConstantsPath, "MODE_UNIT_TEST"),
		)
	}

	setupBody = append(setupBody,
		jen.Add(repo.ModelsPtr...),
		jen.Return(
			jen.Qual(cfg.UsecaseImportPath, bundle.FuncConsDecl.Name.Name).Params(repo.UsecaseParams...),
			jen.Op("&").Id(bundle.StructName).Values(repo.FuncReturn),
		),
	)

	usecaseFile.Commentf("%s initializes mocked dependencies and constructs a %s for testing.", bundle.ConstructName, bundle.InterfaceName)
	usecaseFile.Func().
		Id(bundle.ConstructName).
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Params(
			jen.Qual(cfg.UsecaseImportPath, bundle.InterfaceName),
			jen.Op("*").Id(bundle.StructName),
		).
		Block(setupBody...).
		Line()

	testBody := []jen.Code{
		jen.List(jen.Id("uc"), jen.Id("m")).Op(":=").Id(bundle.ConstructName).Params(jen.Id("t")).Line(),
		jen.Add(resultsFunc...),
	}

	testFuncName := buildTestFuncName(bundle.FuncConsDecl.Name.Name)
	usecaseFile.Commentf("%s runs unit tests for %s.", testFuncName, bundle.InterfaceName)
	usecaseFile.Func().
		Id(testFuncName).
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Block(testBody...).
		Line()

	helper.AppendTestHelpers(usecaseFile)
}

func WriteUsecaseTestFile(
	cfg models.GenConfig,
	bundle *models.UsecaseBundle,
	repo *models.RepoMetadata,
	resultsFunc []jen.Code,
	usecaseFile *jen.File,
) error {
	BuildUsecaseTestFile(cfg, bundle, repo, resultsFunc, usecaseFile)
	return usecaseFile.Save(filepath.Join("tests", "main_test.go"))
}
