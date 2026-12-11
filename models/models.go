package models

import (
	"go/ast"

	"github.com/dave/jennifer/jen"
)

type GenConfig struct {
	currentDir        string
	mainPkg           string
	usecasePkg        string
	usecaseImportPath string
	mocksPath         string
	helperPath        string
	constantsPath     string
}

type UsecaseBundle struct {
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

type RepoMetadata struct {
	structFields  []jen.Code
	modelsPtr     []jen.Code
	funcReturn    jen.Dict
	usecaseParams []jen.Code
	hasGormDB     bool
	dbVarName     string
}
