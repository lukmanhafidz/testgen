package parser

import (
	"path/filepath"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
)

func WriteUsecaseTestFile(
	cfg models.GenConfig,
	bundle *models.UsecaseBundle,
	repo *models.RepoMetadata,
	resultsFunc []jen.Code,
	usecaseFile *jen.File,
) error {
	if len(bundle.UsecaseModelMap) > 0 {
		usecaseFile.Var().Defs(helper.GenerateMockVars(bundle.UsecaseModelMap)...)
	}

	usecaseFile.Type().Id(bundle.StructName).Struct(repo.StructFields...)

	usecaseFile.Func().
		Id(bundle.ConstructName).
		Params().
		Op("*").
		Id(bundle.StructName).
		Block(
			jen.Add(repo.ModelsPtr...),
			jen.Return(jen.Op("&").Id(bundle.StructName).Values(repo.FuncReturn)),
		).
		Line()

	var testBody []jen.Code
	if repo.HasGormDB {
		testBody = append(testBody,
			jen.Qual(cfg.ConstantsPath, "MODE").Op("=").Qual(cfg.ConstantsPath, "MODE_UNIT_TEST"),
			jen.List(jen.Id(repo.DbVarName), jen.Id("_")).Op(":=").Qual(cfg.HelperPath, "GenerateTx").Params(jen.Nil()),
		)
	}
	testBody = append(testBody,
		jen.Id(bundle.StructName+"Test").Op(":=").Id(bundle.ConstructName).Params(),
		jen.Id(bundle.StructName).Op(":=").Qual(cfg.UsecaseImportPath, bundle.FuncConsDecl.Name.Name).Params(repo.UsecaseParams...).Line(),
		jen.Add(resultsFunc...),
	)

	usecaseFile.Func().
		Id(buildTestFuncName(bundle.FuncConsDecl.Name.Name)).
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Block(testBody...).
		Line()

	helper.AppendTestHelpers(usecaseFile, cfg.HelperPath)

	return usecaseFile.Save(filepath.Join("tests", "usecase_test.go"))
}
