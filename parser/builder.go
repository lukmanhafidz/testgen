package parser

import (
	"fmt"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
)

func BuildConstructName(consName string) string {
	if strings.Contains(consName, "Usecase") {
		return strings.ReplaceAll(consName, "Usecase", "TestRepo")
	}
	return consName + "TestRepo"
}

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

		methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], jen.
			Line().
			Func().
			Params(jen.Id("r").Op("*").Id(bundle.StructName)).
			Id(methodName).
			Params(jen.Id("t").Op("*").Qual("testing", "T"),
				jen.Id("usecase").Qual(cfg.UsecaseImportPath, bundle.InterfaceName)).
			Bool().
			Block(
				jen.Id(bundle.InitFuncName).Params(),
				jen.Id("result").Op(":=").True(),
				jen.Return(jen.Id("result"))))

		resultName := "test" + methodIdent + "Result"
		testFunc := jen.Statement{jen.
			Id(resultName).
			Op(":=").
			Id(bundle.StructName+"Test").
			Dot(methodName).
			Params(jen.Id("t"), jen.Id(bundle.StructName)).
			Line().
			Qual("github.com/stretchr/testify/assert", "Equal").
			Params(jen.Id("t"), jen.True(), jen.Id(resultName))}

		resultsFunc = append(resultsFunc, testFunc.Line().Line())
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
