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
	HelperAlias       string
	ConstantsPath     string
	ConstantsAlias    string
	TestHelperPath    string
	MockInputs        []string
	ScanMocks         bool
}

type ModelVar struct {
	VarName    string
	ModelKey   string
	PkgName    string
	TypeName   string
	ImportPath string
	SourceFile string
	MethodName string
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
	ModelVars         []ModelVar
	FileImportsByPath map[string]map[string]string
	MergedImports     map[string]string
}

type RepoMetadata struct {
	GlobalMockVars []jen.Code
	StructFields   []jen.Code
	ModelsPtr      []jen.Code
	FuncReturn     jen.Dict
	UsecaseParams  []jen.Code
	HasGormDB      bool
	DbVarName      string
	NeedsT         bool
}
