package models

import (
	"go/ast"

	"github.com/dave/jennifer/jen"
)

type GenConfig struct {
	CurrentDir        string
	MainPkg           string
	UsecasePkg        string
	UsecaseImportPath string
	MocksPath         string
	HelperPath        string
	ConstantsPath     string
}

type UsecaseBundle struct {
	FilePaths         []string
	StructType        *ast.StructType
	RawStructName     string
	StructName        string
	InterfaceType     *ast.InterfaceType
	InterfaceName     string
	FuncConsDecl      *ast.FuncDecl
	ConstructName     string
	InitFuncName      string
	MethodToFile      map[string]string
	UsecaseModelMap   map[string]string
	ModelSourceFile   map[string]string
	FileImportsByPath map[string]map[string]string
	MergedImports     map[string]string
}

type RepoMetadata struct {
	StructFields  []jen.Code
	ModelsPtr     []jen.Code
	FuncReturn    jen.Dict
	UsecaseParams []jen.Code
	HasGormDB     bool
	DbVarName     string
}
