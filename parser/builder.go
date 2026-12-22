package parser

import (
	"fmt"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
)

// BuildInitFuncName creates the init-data function name without duplicating "init".
func BuildInitFuncName(consName string) string {
	if consName == "" {
		return "initData"
	}

	if strings.Contains(strings.ToLower(consName), "init") {
		return strings.ToLower(consName[:1]) + consName[1:] + "Data"
	}

	return fmt.Sprintf("init%sData", consName)
}

func BuildMethodTestFiles(
	bundle *models.UsecaseBundle,
	cfg models.GenConfig,
	repo *models.RepoMetadata,
	bodyBuilder func(methodIdent string, targetFile *jen.File) []jen.Code,
) ([]string, map[string]*jen.File, map[string][]jen.Code, []jen.Code) {
	defaultMethodFile := helper.PickDefaultMethodFile(bundle.FilePaths)
	var methodFileOrder []string
	methodFuncsByOut := map[string][]jen.Code{}
	methodTestFiles := map[string]*jen.File{}
	var resultsFunc []jen.Code

	for _, methodList := range bundle.InterfaceType.Methods.List {
		if len(methodList.Names) == 0 {
			continue
		}

		methodIdent := methodList.Names[0].Name
		methodName := "Test" + methodIdent

		targetSrc := bundle.MethodToFile[methodIdent]
		if targetSrc == "" {
			targetSrc = defaultMethodFile
		}

		outTestName := helper.OutputTestFileName(targetSrc, cfg.UsecasePkg)
		if _, exists := methodTestFiles[outTestName]; !exists {
			methodTestFiles[outTestName] = jen.NewFile("tests")
			methodFileOrder = append(methodFileOrder, outTestName)
		}

		bodyStmts := []jen.Code{jen.Line()}
		if bodyBuilder != nil {
			if generated := bodyBuilder(methodIdent, methodTestFiles[outTestName]); len(generated) > 0 {
				bodyStmts = generated
			}
		}

		methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], jen.
			Commentf("%s tests %s.%s.", methodName, bundle.InterfaceName, methodIdent).
			Line().
			Func().
			Params(jen.Id("r").Op("*").Id(bundle.StructName)).
			Id(methodName).
			Params(jen.Id("t").Op("*").Qual("testing", "T"),
				jen.Id("usecase").Qual(cfg.UsecaseImportPath, bundle.InterfaceName)).
			Block(
				jen.Id(bundle.InitFuncName).Params(),
				jen.Id("RunTest").Params(
					jen.Id("t"),
					jen.Lit(helper.FormatSuccessTestName(methodIdent)),
					jen.Func().Params(jen.Id("t").Op("*").Qual("testing", "T")).Block(bodyStmts...),
				),
			).
			Line())

		testFunc := jen.Id(bundle.StructName+"Test").
			Dot(methodName).
			Params(jen.Id("t"), jen.Id(bundle.StructName))

		resultsFunc = append(resultsFunc, testFunc.Line())
	}

	if len(methodFileOrder) == 0 {
		outTestName := helper.OutputTestFileName(defaultMethodFile, cfg.UsecasePkg)
		methodTestFiles[outTestName] = jen.NewFile("tests")
		methodFileOrder = append(methodFileOrder, outTestName)
	}

	return methodFileOrder, methodTestFiles, methodFuncsByOut, resultsFunc
}

func buildTestFuncName(constructorName string) string {
	switch {
	case strings.HasPrefix(constructorName, "New"):
		return "Test" + strings.TrimPrefix(constructorName, "New")
	case strings.HasPrefix(constructorName, "Initialize"):
		return "Test" + strings.TrimPrefix(constructorName, "Initialize")
	case strings.HasPrefix(constructorName, "Init"):
		return "Test" + strings.TrimPrefix(constructorName, "Init")
	case strings.HasPrefix(constructorName, "Test"):
		return constructorName
	default:
		return "Test" + constructorName
	}
}
