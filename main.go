package main

import (
	"fmt"
	"go/ast"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/lukmanhafidz/testgen/getters"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"

	"github.com/dave/jennifer/jen"
)

func main() {
	FilePaths := helper.GetFilePaths()
	cfg := loadGenConfig(FilePaths[0])
	bundle := scanUsecaseFiles(FilePaths)

	usecaseFile := jen.NewFile("tests")
	repo := parser.BuildRepoMetadata(bundle, cfg, usecaseFile)
	methodFileOrder, methodTestFiles, methodFuncsByOut, resultsFunc := parser.BuildMethodTestFiles(bundle, cfg, repo)

	allOutputFiles := helper.CollectOutputFiles(usecaseFile, methodFileOrder, methodTestFiles, cfg)
	parser.ResolveModelImports(bundle.UsecaseModelMap, bundle.ModelSourceFile, bundle.FileImportsByPath, bundle.MergedImports, cfg.MainPkg, cfg.CurrentDir, allOutputFiles...)

	if err := os.MkdirAll("tests", 0755); err != nil {
		log.Fatal(err)
	}
	if err := parser.WriteUsecaseTestFile(cfg, bundle, repo, resultsFunc, usecaseFile); err != nil {
		log.Fatalf("error saving usecase_test.go: %v", err)
	}
	if err := helper.WriteMethodTestFiles(methodFileOrder, methodTestFiles, methodFuncsByOut, bundle.InitFuncName, bundle.UsecaseModelMap); err != nil {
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
		HelperPath:        MainPkg + "/helper",
		ConstantsPath:     MainPkg + "/constants",
	}
}

func scanUsecaseFiles(FilePaths []string) *models.UsecaseBundle {
	bundle := &models.UsecaseBundle{
		FilePaths:         FilePaths,
		MethodToFile:      map[string]string{},
		UsecaseModelMap:   map[string]string{},
		ModelSourceFile:   map[string]string{},
		FileImportsByPath: map[string]map[string]string{},
		MergedImports:     map[string]string{},
	}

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
				helper.MergeModelMap(bundle.UsecaseModelMap, bundle.ModelSourceFile, getters.GetModelsFromUsecase(fn), fp)
			}
		}
	}

	if bundle.StructType == nil {
		log.Fatalf("no struct type found in %v", FilePaths)
	}
	if bundle.InterfaceType == nil {
		log.Fatalf("no interface type found in %v", FilePaths)
	}

	helper.MergeModelMap(bundle.UsecaseModelMap, bundle.ModelSourceFile, getters.GetModelsFromInterface(bundle.InterfaceType), FilePaths[0])

	bundle.FuncConsDecl = getters.FindConstructorFunc(allFuncs, bundle.InterfaceName, bundle.RawStructName)
	if bundle.FuncConsDecl == nil {
		log.Fatalf("no constructor function found in %v", FilePaths)
	}

	bundle.StructName = helper.NormalizeStructName(bundle.RawStructName)
	bundle.ConstructName = parser.BuildConstructName(bundle.FuncConsDecl.Name.Name)
	bundle.InitFuncName = fmt.Sprintf("init%sData", bundle.FuncConsDecl.Name.Name)

	return bundle
}
