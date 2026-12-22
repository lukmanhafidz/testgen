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
	GenBody           bool
}

type ModelVar struct {
	VarName     string
	ModelKey    string
	PkgName     string
	TypeName    string
	ImportPath  string
	ImportAlias string
	SourceFile  string
	MethodName  string
}

type MockTypeRef struct {
	ImportPath  string
	ImportAlias string
	PkgName     string
	TypeName    string
	IsPtr       bool
	IsSlice     bool
	IsError     bool
	IsContext   bool
	IsGormTxFn  bool
	BuiltinName string
}

type MockMethodSig struct {
	Name    string
	Params  []MockTypeRef
	Results []MockTypeRef
}

type MockBinding struct {
	VarExpr string
	IsField bool
	Methods map[string]MockMethodSig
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
	MethodDecls       map[string]*ast.FuncDecl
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
	MockBindings   map[string]MockBinding
}
