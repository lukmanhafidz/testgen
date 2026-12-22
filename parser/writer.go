package parser

import (
	"path"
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
	var varDefs []jen.Code
	if len(repo.GlobalMockVars) > 0 {
		varDefs = append(varDefs, jen.Comment("Mocks"))
		varDefs = append(varDefs, repo.GlobalMockVars...)
	}

	if len(bundle.ModelVars) > 0 {
		if len(varDefs) > 0 {
			varDefs = append(varDefs, jen.Line())
		}

		varDefs = append(varDefs, helper.GenerateMockVars(bundle.ModelVars)...)
	}

	if len(varDefs) > 0 {
		usecaseFile.Var().Defs(varDefs...)
	}

	usecaseFile.Type().Id(bundle.StructName).Struct(repo.StructFields...)

	var ctorParams []jen.Code
	var ctorArgs []jen.Code
	if repo.NeedsT {
		ctorParams = append(ctorParams, jen.Id("t").Op("*").Qual("testing", "T"))
		ctorArgs = append(ctorArgs, jen.Id("t"))
	}

	usecaseFile.Commentf("%s initializes mocked dependencies and returns a %s.", bundle.ConstructName, bundle.StructName)
	usecaseFile.Func().
		Id(bundle.ConstructName).
		Params(ctorParams...).
		Op("*").
		Id(bundle.StructName).
		Block(
			jen.Add(repo.ModelsPtr...),
			jen.Return(jen.Op("&").Id(bundle.StructName).Values(repo.FuncReturn)),
		).
		Line()

	var testBody []jen.Code
	if repo.HasGormDB {
		if cfg.ConstantsPath != "" {
			if cfg.ConstantsAlias != "" {
				usecaseFile.ImportAlias(cfg.ConstantsPath, cfg.ConstantsAlias)
			} else {
				usecaseFile.ImportName(cfg.ConstantsPath, path.Base(cfg.ConstantsPath))
			}

			testBody = append(testBody,
				jen.Qual(cfg.ConstantsPath, "MODE").Op("=").Qual(cfg.ConstantsPath, "MODE_UNIT_TEST"),
			)
		}

		usecaseFile.ImportName(cfg.TestHelperPath, "testhelper")
		testBody = append(testBody,
			jen.List(jen.Id(repo.DbVarName), jen.Id("_")).Op(":=").Qual(cfg.TestHelperPath, "MockDBConn").Params(jen.Nil(), jen.False(), jen.False()),
		)
	}

	testBody = append(testBody,
		jen.Id(bundle.StructName+"Test").Op(":=").Id(bundle.ConstructName).Params(ctorArgs...),
		jen.Id(bundle.StructName).Op(":=").Qual(cfg.UsecaseImportPath, bundle.FuncConsDecl.Name.Name).Params(repo.UsecaseParams...).Line(),
		jen.Add(resultsFunc...),
	)

	testFuncName := buildTestFuncName(bundle.FuncConsDecl.Name.Name)
	usecaseFile.Commentf("%s runs unit tests for %s.", testFuncName, bundle.InterfaceName)
	usecaseFile.Func().
		Id(testFuncName).
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Block(testBody...).
		Line()

	helper.AppendTestHelpers(usecaseFile)

	return usecaseFile.Save(filepath.Join("tests", "main_test.go"))
}
