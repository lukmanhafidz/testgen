package main

import (
	"fmt"
	"go/ast"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/lukmanhafidz/testgen/getters"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/parser"

	"github.com/dave/jennifer/jen"
)

func main() {
	var structFields, modelsPtr, interfaceFuncs, resultsFunc, usecaseParams []jen.Code
	var hasGormDB bool
	var dbVarName string
	funcReturn := jen.Dict{}

	filePath := helper.GetFilePath()

	currentDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	mainPkg := parser.ParseModuleName(currentDir)
	usecasePkg := parser.ParsePackageAST(filePath)
	usecasePkgPath := strings.Trim(filepath.ToSlash(helper.Package), "/")
	if usecasePkgPath == "" || usecasePkgPath == "." {
		usecasePkgPath = usecasePkg
	}
	usecaseImportPath := mainPkg + "/" + usecasePkgPath

	usecaseFile := jen.NewFile("tests")
	testFile := jen.NewFile("tests")

	mocksPath := mainPkg + "/mocks"
	helperPath := mainPkg + "/helper"
	constantsPath := mainPkg + "/constants"

	structType, structName := getters.GetStructType(filePath)
	if structType == nil {
		log.Fatalf("no struct type found in %s", filePath)
	}
	if strings.Contains(structName, "Usecase") {
		structName = strings.ReplaceAll(structName, "Usecase", "TestRepo")
	}

	for _, structVar := range structType.Fields.List {
		pkgAlias, typeName := extractSelector(structVar.Type)
		if typeName == "" {
			continue
		}

		for _, fieldIdent := range structVar.Names {
			fieldName := fieldIdent.Name
			if strings.HasPrefix(typeName, "I") {
				structFields = append(structFields, jen.
					Id(fieldName).
					Op("*").
					Qual(mocksPath, typeName))

				modelsPtr = append(modelsPtr, jen.
					Id(fieldName).
					Op(":=").
					Id("new").
					Params(jen.Qual(mocksPath, typeName)).
					Line())

				funcReturn[jen.Id(fieldName)] = jen.Id(fieldName)

				usecaseParams = append(usecaseParams, jen.
					Id(structName+"Test").
					Dot(fieldName))
			} else {
				if pkgAlias == "gorm" && typeName == "DB" {
					hasGormDB = true
					dbVarName = fieldName
				}
				usecaseParams = append(usecaseParams, jen.Id(fieldName))
			}
		}
	}

	var funcConsDecl *ast.FuncDecl
	funcTypes := getters.GetFuncType(filePath)

	usecaseModelMap := map[string]string{}

	interfaceType, interfaceName := getters.GetInterfaceType(filePath)
	if interfaceType == nil {
		log.Fatalf("no interface type found in %s", filePath)
	}
	mergeModelMap(usecaseModelMap, getters.GetModelsFromInterface(interfaceType))

	for _, funcs := range funcTypes {
		if strings.HasPrefix(funcs.Name.Name, "New") {
			funcConsDecl = funcs
			continue
		}

		// must be method
		if funcs.Recv == nil {
			continue
		}

		mergeModelMap(usecaseModelMap, getters.GetModelsFromUsecase(funcs))
	}

	if funcConsDecl == nil {
		log.Fatalf("no constructor function (New*) found in %s", filePath)
	}

	usecaseImports := parser.ParseImportAST(filePath)
	resolveModelImports(usecaseModelMap, usecaseImports, mainPkg, currentDir, usecaseFile, testFile)

	// 1. Build tests/usecase_test.go
	if len(usecaseModelMap) > 0 {
		usecaseFile.Var().Defs(helper.GenerateMockVars(usecaseModelMap)...)
	}

	usecaseFile.Type().
		Id(structName).
		Struct(structFields...)

	constructName := funcConsDecl.Name.Name + "TestRepo"
	if strings.Contains(funcConsDecl.Name.Name, "Usecase") {
		constructName = strings.ReplaceAll(funcConsDecl.Name.Name, "Usecase", "TestRepo")
	}

	usecaseFile.Func().
		Id(constructName).
		Params().
		Op("*").
		Id(structName).
		Block(
			jen.Add(modelsPtr...),
			jen.Return(jen.
				Op("&").
				Id(structName).
				Values(funcReturn)),
		).
		Line()

	initFuncName := fmt.Sprintf("init%sData", funcConsDecl.Name.Name)

	for _, methodList := range interfaceType.Methods.List {
		if len(methodList.Names) == 0 {
			continue
		}
		methodIdent := methodList.Names[0].Name
		methodName := "Test" + methodIdent

		interfaceFuncs = append(interfaceFuncs, jen.
			Line().
			Func().
			Params(jen.
				Id("r").
				Op("*").
				Id(structName)).
			Id(methodName).
			Params(jen.Id("t").Op("*").Qual("testing", "T"),
				jen.Id("usecase").Qual(usecaseImportPath, interfaceName)).
			Bool().
			Block(
				jen.Id(initFuncName).Params(),
				jen.Id("result").Op(":=").True(),
				jen.Return(jen.Id("result"))))

		resultName := "test" + methodIdent + "Result"
		testFunc := jen.Statement{jen.
			Id(resultName).
			Op(":=").
			Id(structName + "Test").
			Dot(methodName).
			Params(jen.Id("t"), jen.Id(structName)).
			Line().
			Qual("github.com/stretchr/testify/assert", "Equal").
			Params(
				jen.Id("t"),
				jen.True(),
				jen.Id(resultName))}

		resultsFunc = append(resultsFunc, testFunc.Line().Line())
	}

	var testBody []jen.Code
	if hasGormDB {
		testBody = append(testBody,
			jen.Qual(constantsPath, "MODE").Op("=").Qual(constantsPath, "MODE_UNIT_TEST"),
			jen.List(jen.Id(dbVarName), jen.Id("_")).Op(":=").Qual(helperPath, "GenerateTx").Params(jen.Nil()),
		)
	}
	testBody = append(testBody,
		jen.Id(structName+"Test").Op(":=").Id(constructName).Params(),
		jen.Id(structName).Op(":=").Qual(usecaseImportPath, funcConsDecl.Name.Name).Params(usecaseParams...).Line(),
		jen.Add(resultsFunc...),
	)

	usecaseName := strings.ReplaceAll(funcConsDecl.Name.Name, "New", "Test")
	usecaseFile.Func().
		Id(usecaseName).
		Params(jen.
			Id("t").
			Op("*").
			Qual("testing", "T")).
		Block(testBody...).
		Line()

	usecaseFile.Func().
		Id("MockDBConn").
		Params(jen.Id("isCommit"), jen.Id("isRollback").Bool()).
		Op("*").Qual("gorm.io/gorm", "DB").
		Block(
			jen.List(jen.Id("db"), jen.Id("sqlMock")).Op(":=").Qual(helperPath, "GenerateTx").Params(jen.Nil()).Line(),
			jen.If(jen.Id("isCommit")).Block(
				jen.Id("sqlMock").Dot("ExpectBegin").Params(),
				jen.Id("sqlMock").Dot("ExpectCommit").Params(),
			).Else().If(jen.Id("isRollback")).Block(
				jen.Id("sqlMock").Dot("ExpectBegin").Params(),
				jen.Id("sqlMock").Dot("ExpectRollback").Params(),
			).Line(),
			jen.Return(jen.Id("db")),
		).
		Line()

	usecaseFile.Func().
		Id("RunTest").
		Params(
			jen.Id("t").Op("*").Qual("testing", "T"),
			jen.Id("name").String(),
			jen.Id("fn").Func().Params(jen.Id("t").Op("*").Qual("testing", "T")),
		).
		Block(
			jen.Id("t").Dot("Helper").Params().Line(),
			jen.If(jen.Op("!").Id("t").Dot("Run").Params(jen.Id("name"), jen.Id("fn"))).Block(
				jen.Id("t").Dot("FailNow").Params(),
			),
		)

	// 2. Build tests/<filename>_test.go
	testFile.Add(interfaceFuncs...)

	testFile.Func().
		Id(initFuncName).
		Params().
		Block(helper.GenerateInit(usecaseModelMap)...).
		Line()

	if err := os.MkdirAll("tests", 0755); err != nil {
		log.Fatal(err)
	}

	if err := usecaseFile.Save(filepath.Join("tests", "usecase_test.go")); err != nil {
		log.Fatalf("error saving usecase_test.go: %v", err)
	}

	fileName := strings.TrimSuffix(helper.FileName, ".go")
	if err := testFile.Save(filepath.Join("tests", fileName+"_test.go")); err != nil {
		log.Fatalf("error saving %s_test.go: %v", fileName, err)
	}
}

func extractSelector(expr ast.Expr) (string, string) {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			return pkgIdent.Name, sel.Sel.Name
		}
	}
	return "", ""
}

func mergeModelMap(dst, src map[string]string) {
	for k, v := range src {
		if _, exists := dst[k]; !exists {
			dst[k] = v
		}
	}
}

func resolveModelImports(
	usecaseModelMap map[string]string,
	usecaseImports map[string]string,
	mainPkg, currentDir string,
	files ...*jen.File,
) {
	importAliasMap := map[string]bool{}
	for _, importAlias := range usecaseImports {
		if importAlias != "" {
			importAliasMap[importAlias] = true
		}
	}

	for modelKey := range usecaseModelMap {
		parts := strings.Split(modelKey, ".")
		if len(parts) < 2 {
			delete(usecaseModelMap, modelKey)
			continue
		}
		pkgName := parts[0]

		matchedPath := ""
		matchedAlias := ""

		for importPath, importAlias := range usecaseImports {
			if importAlias == pkgName {
				matchedPath = importPath
				matchedAlias = importAlias
				break
			}
		}

		if matchedPath == "" {
			for importPath, importAlias := range usecaseImports {
				if importAlias != "" {
					continue
				}
				importPkg := path.Base(importPath)
				if importPkg == pkgName && !importAliasMap[pkgName] {
					matchedPath = importPath
					break
				}
				if strings.HasPrefix(importPath, mainPkg+"/") {
					relDir := strings.TrimPrefix(importPath, mainPkg+"/")
					if parser.ParseDirPackageName(filepath.Join(currentDir, filepath.FromSlash(relDir))) == pkgName {
						matchedPath = importPath
						break
					}
				}
			}
		}

		if matchedPath == "" || helper.IsExcludedLibrary(matchedPath) {
			delete(usecaseModelMap, modelKey)
			continue
		}

		usecaseModelMap[modelKey] = matchedPath
		for _, f := range files {
			if matchedAlias != "" {
				f.ImportAlias(matchedPath, matchedAlias)
			} else {
				f.ImportName(matchedPath, pkgName)
			}
		}
	}
}
