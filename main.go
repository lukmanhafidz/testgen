package main

import (
	"go/ast"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/lukmanhafidz/testgen/getters"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
	"github.com/lukmanhafidz/testgen/resolver"

	"github.com/dave/jennifer/jen"
)

func main() {
	FilePaths := helper.GetFilePaths()
	cfg := loadGenConfig(FilePaths[0])
	bundle := scanUsecaseFiles(FilePaths)
	parser.ResolveConfigImports(&cfg, bundle.MergedImports)

	mockIdx, err := resolver.BuildMockIndex(cfg)
	if err != nil {
		log.Fatal(err)
	}

	usecaseFile := jen.NewFile("tests")
	repo := resolver.BuildRepoMetadata(bundle, cfg, usecaseFile, mockIdx)
	methodFileOrder, methodTestFiles, methodFuncsByOut, resultsFunc := parser.BuildMethodTestFiles(bundle, cfg, repo)

	allOutputFiles := helper.CollectOutputFiles(usecaseFile, methodFileOrder, methodTestFiles, cfg)
	bundle.ModelVars = parser.ResolveModelImports(bundle.ModelVars, bundle.FileImportsByPath, bundle.MergedImports, cfg.MainPkg, cfg.CurrentDir, allOutputFiles...)

	if err := os.MkdirAll("tests", 0755); err != nil {
		log.Fatal(err)
	}
	if err := helper.GenerateTestHelperFile(); err != nil {
		log.Fatal(err)
	}
	if err := parser.WriteUsecaseTestFile(cfg, bundle, repo, resultsFunc, usecaseFile); err != nil {
		log.Fatalf("error saving usecase_test.go: %v", err)
	}
	if err := helper.WriteMethodTestFiles(methodFileOrder, methodTestFiles, methodFuncsByOut, bundle.InitFuncName, bundle.ModelVars); err != nil {
		log.Fatal(err)
	}
}

func loadGenConfig(firstFile string) models.GenConfig {
	CurrentDir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	MainPkg := parser.ParseModuleName(CurrentDir)
	UsecasePkg := parser.ParsePackageAST(firstFile)
	usecasePkgPath := strings.Trim(filepath.ToSlash(helper.Package), "/")
	if usecasePkgPath == "" || usecasePkgPath == "." {
		usecasePkgPath = UsecasePkg
	}

	return models.GenConfig{
		CurrentDir:        CurrentDir,
		MainPkg:           MainPkg,
		UsecasePkg:        UsecasePkg,
		UsecaseImportPath: MainPkg + "/" + usecasePkgPath,
		MocksPath:         MainPkg + "/mocks",
		TestHelperPath:    MainPkg + "/tests/helper",
		MockInputs:        helper.MockInputs,
		ScanMocks:         helper.ScanMocks,
	}
}

func scanUsecaseFiles(FilePaths []string) *models.UsecaseBundle {
	bundle := &models.UsecaseBundle{
		FilePaths:         FilePaths,
		MethodToFile:      map[string]string{},
		FileImportsByPath: map[string]map[string]string{},
		MergedImports:     map[string]string{},
	}

	seenVars := map[string]bool{}
	var allFuncs []*ast.FuncDecl
	for _, fp := range FilePaths {
		imports := parser.ParseImportAST(fp)
		bundle.FileImportsByPath[fp] = imports
		for impPath, alias := range imports {
			if _, exists := bundle.MergedImports[impPath]; !exists || alias != "" {
				bundle.MergedImports[impPath] = alias
			}
		}

		if bundle.StructType == nil {
			bundle.StructType, bundle.RawStructName = getters.GetStructType(fp)
		}
		if bundle.InterfaceType == nil {
			bundle.InterfaceType, bundle.InterfaceName = getters.GetInterfaceType(fp)
		}

		funcs := getters.GetFuncType(fp)
		allFuncs = append(allFuncs, funcs...)
		for _, fn := range funcs {
			if fn != nil && fn.Recv != nil {
				bundle.MethodToFile[fn.Name.Name] = fp
				bundle.ModelVars = helper.AppendModelVars(bundle.ModelVars, seenVars, getters.GetModelsFromUsecase(fn), fp, fn.Name.Name)
			}
		}
	}

	if bundle.StructType == nil {
		log.Fatalf("no struct type found in %v", FilePaths)
	}
	if bundle.InterfaceType == nil {
		log.Fatalf("no interface type found in %v", FilePaths)
	}

	if bundle.InterfaceType.Methods != nil {
		for _, method := range bundle.InterfaceType.Methods.List {
			methodName := ""
			if len(method.Names) > 0 {
				methodName = method.Names[0].Name
			}
			bundle.ModelVars = helper.AppendModelVars(bundle.ModelVars, seenVars, getters.GetInterfaceMethodModels(method), FilePaths[0], methodName)
		}
	}

	bundle.FuncConsDecl = getters.FindConstructorFunc(allFuncs, bundle.InterfaceName, bundle.RawStructName)
	if bundle.FuncConsDecl == nil {
		log.Fatalf("no constructor function found in %v", FilePaths)
	}

	bundle.StructName = helper.NormalizeStructName(bundle.RawStructName)
	bundle.ConstructName = parser.BuildConstructName(bundle.FuncConsDecl.Name.Name)
	bundle.InitFuncName = parser.BuildInitFuncName(bundle.FuncConsDecl.Name.Name)

	return bundle
}
