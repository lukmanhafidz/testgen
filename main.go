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

type parsedFile struct {
	path    string
	imports map[string]string
	funcs   []*ast.FuncDecl
}

type genConfig struct {
	currentDir        string
	mainPkg           string
	usecasePkg        string
	usecaseImportPath string
	mocksPath         string
	helperPath        string
	constantsPath     string
}

type usecaseBundle struct {
	filePaths         []string
	structType        *ast.StructType
	rawStructName     string
	structName        string
	interfaceType     *ast.InterfaceType
	interfaceName     string
	funcConsDecl      *ast.FuncDecl
	constructName     string
	initFuncName      string
	methodToFile      map[string]string
	usecaseModelMap   map[string]string
	modelSourceFile   map[string]string
	fileImportsByPath map[string]map[string]string
	mergedImports     map[string]string
}

type repoMetadata struct {
	structFields  []jen.Code
	modelsPtr     []jen.Code
	funcReturn    jen.Dict
	usecaseParams []jen.Code
	hasGormDB     bool
	dbVarName     string
}

func main() {
	filePaths := helper.GetFilePaths()
	cfg := loadGenConfig(filePaths[0])
	bundle := scanUsecaseFiles(filePaths)

	usecaseFile := jen.NewFile("tests")
	repo := buildRepoMetadata(bundle, cfg, usecaseFile)
	methodFileOrder, methodTestFiles, methodFuncsByOut, resultsFunc := buildMethodTestFiles(bundle, cfg, repo)

	allOutputFiles := collectOutputFiles(usecaseFile, methodFileOrder, methodTestFiles, cfg)
	resolveModelImports(bundle.usecaseModelMap, bundle.modelSourceFile, bundle.fileImportsByPath, bundle.mergedImports, cfg.mainPkg, cfg.currentDir, allOutputFiles...)

	if err := os.MkdirAll("tests", 0755); err != nil {
		log.Fatal(err)
	}
	if err := writeUsecaseTestFile(cfg, bundle, repo, resultsFunc, usecaseFile); err != nil {
		log.Fatalf("error saving usecase_test.go: %v", err)
	}
	if err := writeMethodTestFiles(methodFileOrder, methodTestFiles, methodFuncsByOut, bundle.initFuncName, bundle.usecaseModelMap); err != nil {
		log.Fatal(err)
	}
}

func loadGenConfig(firstFile string) genConfig {
	currentDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	mainPkg := parser.ParseModuleName(currentDir)
	usecasePkg := parser.ParsePackageAST(firstFile)
	usecasePkgPath := strings.Trim(filepath.ToSlash(helper.Package), "/")
	if usecasePkgPath == "" || usecasePkgPath == "." {
		usecasePkgPath = usecasePkg
	}

	return genConfig{
		currentDir:        currentDir,
		mainPkg:           mainPkg,
		usecasePkg:        usecasePkg,
		usecaseImportPath: mainPkg + "/" + usecasePkgPath,
		mocksPath:         mainPkg + "/mocks",
		helperPath:        mainPkg + "/helper",
		constantsPath:     mainPkg + "/constants",
	}
}

func scanUsecaseFiles(filePaths []string) *usecaseBundle {
	bundle := &usecaseBundle{
		filePaths:         filePaths,
		methodToFile:      map[string]string{},
		usecaseModelMap:   map[string]string{},
		modelSourceFile:   map[string]string{},
		fileImportsByPath: map[string]map[string]string{},
		mergedImports:     map[string]string{},
	}

	var allFuncs []*ast.FuncDecl
	for _, fp := range filePaths {
		imports := parser.ParseImportAST(fp)
		bundle.fileImportsByPath[fp] = imports
		for impPath, alias := range imports {
			if _, exists := bundle.mergedImports[impPath]; !exists || alias != "" {
				bundle.mergedImports[impPath] = alias
			}
		}

		if bundle.structType == nil {
			bundle.structType, bundle.rawStructName = getters.GetStructType(fp)
		}
		if bundle.interfaceType == nil {
			bundle.interfaceType, bundle.interfaceName = getters.GetInterfaceType(fp)
		}

		funcs := getters.GetFuncType(fp)
		allFuncs = append(allFuncs, funcs...)
		for _, fn := range funcs {
			if fn != nil && fn.Recv != nil {
				bundle.methodToFile[fn.Name.Name] = fp
				mergeModelMap(bundle.usecaseModelMap, bundle.modelSourceFile, getters.GetModelsFromUsecase(fn), fp)
			}
		}
	}

	if bundle.structType == nil {
		log.Fatalf("no struct type found in %v", filePaths)
	}
	if bundle.interfaceType == nil {
		log.Fatalf("no interface type found in %v", filePaths)
	}

	mergeModelMap(bundle.usecaseModelMap, bundle.modelSourceFile, getters.GetModelsFromInterface(bundle.interfaceType), filePaths[0])

	bundle.funcConsDecl = getters.FindConstructorFunc(allFuncs, bundle.interfaceName, bundle.rawStructName)
	if bundle.funcConsDecl == nil {
		log.Fatalf("no constructor function found in %v", filePaths)
	}

	bundle.structName = normalizeStructName(bundle.rawStructName)
	bundle.constructName = buildConstructName(bundle.funcConsDecl.Name.Name)
	bundle.initFuncName = fmt.Sprintf("init%sData", bundle.funcConsDecl.Name.Name)

	return bundle
}

func normalizeStructName(raw string) string {
	if strings.Contains(raw, "Usecase") {
		return strings.ReplaceAll(raw, "Usecase", "TestRepo")
	}
	if !strings.Contains(raw, "TestRepo") {
		return raw + "TestRepo"
	}
	return raw
}

func buildConstructName(consName string) string {
	if strings.Contains(consName, "Usecase") {
		return strings.ReplaceAll(consName, "Usecase", "TestRepo")
	}
	return consName + "TestRepo"
}

func buildRepoMetadata(bundle *usecaseBundle, cfg genConfig, usecaseFile *jen.File) *repoMetadata {
	repo := &repoMetadata{funcReturn: jen.Dict{}}
	paramExprByType := map[string][]jen.Code{}
	var orderedFieldParams []jen.Code

	for _, structVar := range bundle.structType.Fields.List {
		pkgAlias, typeName, isPtr := extractSelector(structVar.Type)
		if typeName == "" {
			continue
		}

		for _, fieldIdent := range structVar.Names {
			fieldName := fieldIdent.Name
			typeKey := pkgAlias + "." + typeName
			var paramExpr jen.Code

			if strings.HasPrefix(typeName, "I") {
				repo.structFields = append(repo.structFields, jen.Id(fieldName).Op("*").Qual(cfg.mocksPath, typeName))
				repo.modelsPtr = append(repo.modelsPtr, jen.Id(fieldName).Op(":=").Id("new").Params(jen.Qual(cfg.mocksPath, typeName)).Line())
				repo.funcReturn[jen.Id(fieldName)] = jen.Id(fieldName)
				paramExpr = jen.Id(bundle.structName + "Test").Dot(fieldName)
			} else if pkgAlias == "gorm" && typeName == "DB" {
				repo.hasGormDB = true
				repo.dbVarName = fieldName
				paramExpr = jen.Id(fieldName)
			} else {
				fieldTypeCode := buildFieldTypeCode(pkgAlias, typeName, isPtr, bundle.mergedImports, cfg.mainPkg, cfg.currentDir, usecaseFile)
				repo.structFields = append(repo.structFields, jen.Id(fieldName).Add(fieldTypeCode))
				repo.modelsPtr = append(repo.modelsPtr, jen.Var().Id(fieldName).Add(fieldTypeCode).Line())
				repo.funcReturn[jen.Id(fieldName)] = jen.Id(fieldName)
				paramExpr = jen.Id(bundle.structName + "Test").Dot(fieldName)
			}

			paramExprByType[typeKey] = append(paramExprByType[typeKey], paramExpr)
			orderedFieldParams = append(orderedFieldParams, paramExpr)
		}
	}

	repo.usecaseParams = matchConstructorParams(bundle.funcConsDecl, paramExprByType, orderedFieldParams)
	return repo
}

func buildMethodTestFiles(
	bundle *usecaseBundle,
	cfg genConfig,
	repo *repoMetadata,
) ([]string, map[string]*jen.File, map[string][]jen.Code, []jen.Code) {
	defaultMethodFile := pickDefaultMethodFile(bundle.filePaths)
	var methodFileOrder []string
	methodFuncsByOut := map[string][]jen.Code{}
	methodTestFiles := map[string]*jen.File{}
	var resultsFunc []jen.Code

	for _, methodList := range bundle.interfaceType.Methods.List {
		if len(methodList.Names) == 0 {
			continue
		}
		methodIdent := methodList.Names[0].Name
		methodName := "Test" + methodIdent

		targetSrc := bundle.methodToFile[methodIdent]
		if targetSrc == "" {
			targetSrc = defaultMethodFile
		}
		outTestName := outputTestFileName(targetSrc, cfg.usecasePkg)
		if _, exists := methodTestFiles[outTestName]; !exists {
			methodTestFiles[outTestName] = jen.NewFile("tests")
			methodFileOrder = append(methodFileOrder, outTestName)
		}

		methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], jen.
			Line().
			Func().
			Params(jen.Id("r").Op("*").Id(bundle.structName)).
			Id(methodName).
			Params(jen.Id("t").Op("*").Qual("testing", "T"),
				jen.Id("usecase").Qual(cfg.usecaseImportPath, bundle.interfaceName)).
			Bool().
			Block(
				jen.Id(bundle.initFuncName).Params(),
				jen.Id("result").Op(":=").True(),
				jen.Return(jen.Id("result"))))

		resultName := "test" + methodIdent + "Result"
		testFunc := jen.Statement{jen.
			Id(resultName).
			Op(":=").
			Id(bundle.structName + "Test").
			Dot(methodName).
			Params(jen.Id("t"), jen.Id(bundle.structName)).
			Line().
			Qual("github.com/stretchr/testify/assert", "Equal").
			Params(jen.Id("t"), jen.True(), jen.Id(resultName))}

		resultsFunc = append(resultsFunc, testFunc.Line().Line())
	}

	if len(methodFileOrder) == 0 {
		outTestName := outputTestFileName(defaultMethodFile, cfg.usecasePkg)
		methodTestFiles[outTestName] = jen.NewFile("tests")
		methodFileOrder = append(methodFileOrder, outTestName)
	}

	return methodFileOrder, methodTestFiles, methodFuncsByOut, resultsFunc
}

func collectOutputFiles(
	usecaseFile *jen.File,
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	cfg genConfig,
) []*jen.File {
	files := make([]*jen.File, 0, 1+len(methodFileOrder))
	files = append(files, usecaseFile)
	for _, outName := range methodFileOrder {
		files = append(files, methodTestFiles[outName])
	}
	for _, f := range files {
		f.ImportName(cfg.usecaseImportPath, cfg.usecasePkg)
	}
	return files
}

func writeUsecaseTestFile(
	cfg genConfig,
	bundle *usecaseBundle,
	repo *repoMetadata,
	resultsFunc []jen.Code,
	usecaseFile *jen.File,
) error {
	if len(bundle.usecaseModelMap) > 0 {
		usecaseFile.Var().Defs(helper.GenerateMockVars(bundle.usecaseModelMap)...)
	}

	usecaseFile.Type().Id(bundle.structName).Struct(repo.structFields...)

	usecaseFile.Func().
		Id(bundle.constructName).
		Params().
		Op("*").
		Id(bundle.structName).
		Block(
			jen.Add(repo.modelsPtr...),
			jen.Return(jen.Op("&").Id(bundle.structName).Values(repo.funcReturn)),
		).
		Line()

	var testBody []jen.Code
	if repo.hasGormDB {
		testBody = append(testBody,
			jen.Qual(cfg.constantsPath, "MODE").Op("=").Qual(cfg.constantsPath, "MODE_UNIT_TEST"),
			jen.List(jen.Id(repo.dbVarName), jen.Id("_")).Op(":=").Qual(cfg.helperPath, "GenerateTx").Params(jen.Nil()),
		)
	}
	testBody = append(testBody,
		jen.Id(bundle.structName+"Test").Op(":=").Id(bundle.constructName).Params(),
		jen.Id(bundle.structName).Op(":=").Qual(cfg.usecaseImportPath, bundle.funcConsDecl.Name.Name).Params(repo.usecaseParams...).Line(),
		jen.Add(resultsFunc...),
	)

	usecaseFile.Func().
		Id(buildTestFuncName(bundle.funcConsDecl.Name.Name)).
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Block(testBody...).
		Line()

	appendTestHelpers(usecaseFile, cfg.helperPath)

	return usecaseFile.Save(filepath.Join("tests", "usecase_test.go"))
}

func appendTestHelpers(usecaseFile *jen.File, helperPath string) {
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
}

func writeMethodTestFiles(
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
	initFuncName string,
	usecaseModelMap map[string]string,
) error {
	for i, outName := range methodFileOrder {
		tf := methodTestFiles[outName]
		tf.Add(methodFuncsByOut[outName]...)
		if i == 0 {
			tf.Func().
				Id(initFuncName).
				Params().
				Block(helper.GenerateInit(usecaseModelMap)...).
				Line()
		}
		if err := tf.Save(filepath.Join("tests", outName)); err != nil {
			return fmt.Errorf("error saving %s: %w", outName, err)
		}
	}
	return nil
}

func extractSelector(expr ast.Expr) (string, string, bool) {
	isPtr := false
	if star, ok := expr.(*ast.StarExpr); ok {
		isPtr = true
		expr = star.X
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			return pkgIdent.Name, sel.Sel.Name, isPtr
		}
	}
	return "", "", isPtr
}

func matchConstructorParams(
	cons *ast.FuncDecl,
	paramExprByType map[string][]jen.Code,
	fallback []jen.Code,
) []jen.Code {
	if cons == nil || cons.Type == nil || cons.Type.Params == nil || len(cons.Type.Params.List) == 0 {
		return fallback
	}

	usedIdx := map[string]int{}
	var params []jen.Code
	for _, p := range cons.Type.Params.List {
		pkgAlias, typeName, _ := extractSelector(p.Type)
		if typeName == "" {
			return fallback
		}
		typeKey := pkgAlias + "." + typeName
		candidates := paramExprByType[typeKey]
		count := len(p.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			idx := usedIdx[typeKey]
			if idx >= len(candidates) {
				return fallback
			}
			params = append(params, candidates[idx])
			usedIdx[typeKey] = idx + 1
		}
	}
	return params
}

func buildFieldTypeCode(
	pkgAlias, typeName string,
	isPtr bool,
	imports map[string]string,
	mainPkg, currentDir string,
	file *jen.File,
) jen.Code {
	matchedPath, matchedAlias := resolvePkgImport(pkgAlias, imports, mainPkg, currentDir)
	var base jen.Code
	if matchedPath != "" {
		if matchedAlias != "" {
			file.ImportAlias(matchedPath, matchedAlias)
		} else {
			file.ImportName(matchedPath, pkgAlias)
		}
		base = jen.Qual(matchedPath, typeName)
	} else {
		base = jen.Id(pkgAlias).Dot(typeName)
	}
	if isPtr {
		return jen.Op("*").Add(base)
	}
	return base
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

func pickDefaultMethodFile(filePaths []string) string {
	for _, fp := range filePaths {
		if strings.TrimSuffix(filepath.Base(fp), ".go") != "usecase" {
			return fp
		}
	}
	return filePaths[0]
}

func outputTestFileName(sourcePath, usecasePkg string) string {
	base := strings.TrimSuffix(filepath.Base(sourcePath), ".go")
	if base == "usecase" {
		pkgPrefix := strings.ToLower(usecasePkg)
		if pkgPrefix == "" {
			pkgPrefix = "generated"
		}
		base = pkgPrefix + "_usecase"
	}
	return base + "_test.go"
}

func mergeModelMap(dst, srcFiles, src map[string]string, sourceFile string) {
	for k, v := range src {
		if _, exists := dst[k]; !exists {
			dst[k] = v
			srcFiles[k] = sourceFile
		}
	}
}

func resolvePkgImport(pkgName string, imports map[string]string, mainPkg, currentDir string) (string, string) {
	importAliasMap := map[string]bool{}
	for _, importAlias := range imports {
		if importAlias != "" {
			importAliasMap[importAlias] = true
		}
	}

	for importPath, importAlias := range imports {
		if importAlias == pkgName {
			return importPath, importAlias
		}
	}

	for importPath, importAlias := range imports {
		if importAlias != "" {
			continue
		}
		if path.Base(importPath) == pkgName && !importAliasMap[pkgName] {
			return importPath, ""
		}
		if strings.HasPrefix(importPath, mainPkg+"/") {
			relDir := strings.TrimPrefix(importPath, mainPkg+"/")
			if parser.ParseDirPackageName(filepath.Join(currentDir, filepath.FromSlash(relDir))) == pkgName {
				return importPath, ""
			}
		}
	}

	return "", ""
}

func resolveModelImports(
	usecaseModelMap map[string]string,
	modelSourceFile map[string]string,
	fileImportsByPath map[string]map[string]string,
	mergedImports map[string]string,
	mainPkg, currentDir string,
	files ...*jen.File,
) {
	for modelKey := range usecaseModelMap {
		parts := strings.Split(modelKey, ".")
		if len(parts) < 2 {
			delete(usecaseModelMap, modelKey)
			continue
		}
		pkgName := parts[0]

		var matchedPath, matchedAlias string
		if srcFile := modelSourceFile[modelKey]; srcFile != "" {
			if srcImports, ok := fileImportsByPath[srcFile]; ok {
				matchedPath, matchedAlias = resolvePkgImport(pkgName, srcImports, mainPkg, currentDir)
			}
		}
		if matchedPath == "" {
			matchedPath, matchedAlias = resolvePkgImport(pkgName, mergedImports, mainPkg, currentDir)
		}

		if matchedPath != "" {
			if helper.IsExcludedLibrary(matchedPath) {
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
			continue
		}

		if helper.IsExcludedLibraryName(pkgName) {
			delete(usecaseModelMap, modelKey)
			continue
		}

		// Keep unresolved non-library model packages (e.g. partial snippet files without full imports)
		usecaseModelMap[modelKey] = ""
	}
}
