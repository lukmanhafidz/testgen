package getters

import (
	"go/ast"
	"go/token"
	"sort"
	"strings"

	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/parser"
)

func GetFuncType(node *ast.File) []*ast.FuncDecl {
	return parser.ExtractFuncsFromAST(node)
}

func GetStructType(node *ast.File) (*ast.StructType, string) {
	var structType *ast.StructType

	typeSpec := parser.ExtractTypeFromAST(structType, node)
	if typeSpec == nil {
		return nil, ""
	}

	if st, ok := typeSpec.Type.(*ast.StructType); ok {
		structType = st
	}

	return structType, typeSpec.Name.Name
}

func GetInterfaceType(node *ast.File) (*ast.InterfaceType, string) {
	var ifaceType *ast.InterfaceType

	typeSpec := parser.ExtractTypeFromAST(ifaceType, node)
	if typeSpec == nil {
		return nil, ""
	}

	if it, ok := typeSpec.Type.(*ast.InterfaceType); ok {
		ifaceType = it
	}

	return ifaceType, typeSpec.Name.Name
}

func readFieldListTypes(fields *ast.FieldList, result map[string]string) {
	if fields == nil {
		return
	}

	for _, field := range fields.List {
		helper.ReadExprType(field.Type, result)
	}
}

// GetInterfaceMethodModels extracts selector types referenced in a single interface method signature.
func GetInterfaceMethodModels(method *ast.Field) map[string]string {
	result := map[string]string{}
	if method == nil {
		return result
	}

	fnType, ok := method.Type.(*ast.FuncType)
	if !ok {
		return result
	}

	readFieldListTypes(fnType.Params, result)
	readFieldListTypes(fnType.Results, result)
	return result
}

func GetModelsFromUsecase(fn *ast.FuncDecl) map[string]string {
	result := map[string]string{}
	if fn == nil || fn.Type == nil {
		return result
	}

	// params and return values
	readFieldListTypes(fn.Type.Params, result)
	readFieldListTypes(fn.Type.Results, result)

	// body
	if fn.Body != nil {
		ast.Inspect(fn.Body, func(n ast.Node) bool {

			switch x := n.(type) {

			case *ast.CompositeLit:
				helper.ReadExprType(x.Type, result)

			case *ast.ValueSpec:
				if x.Type != nil {
					helper.ReadExprType(x.Type, result)
				}

			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "new" {
					if len(x.Args) > 0 {
						helper.ReadExprType(x.Args[0], result)
					}
				}
			}

			return true
		})
	}

	return result
}

// FindConstructorFunc locates a no-receiver constructor returning one of targetTypes,
// preferring New*/Initialize*/Init* names and optionally falling back to prefix matching.
func FindConstructorFunc(funcs []*ast.FuncDecl, exportedOnly, fallbackByPrefix bool, targetTypes ...string) *ast.FuncDecl {
	targets := map[string]bool{}
	for _, t := range targetTypes {
		if t != "" {
			targets[t] = true
		}
	}

	var candidates []*ast.FuncDecl
	for _, fn := range funcs {
		if fn == nil || fn.Recv != nil || fn.Type == nil || fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
			continue
		}

		if exportedOnly && !token.IsExported(fn.Name.Name) {
			continue
		}

		expr := fn.Type.Results.List[0].Type
		if star, ok := expr.(*ast.StarExpr); ok {
			expr = star.X
		}

		if ident, ok := expr.(*ast.Ident); ok && targets[ident.Name] {
			candidates = append(candidates, fn)
		}
	}

	if len(candidates) > 0 {
		sort.Slice(candidates, func(i, j int) bool {
			pi := ctorPrefixPriority(candidates[i].Name.Name)
			pj := ctorPrefixPriority(candidates[j].Name.Name)
			if pi != pj {
				return pi < pj
			}

			return candidates[i].Name.Name < candidates[j].Name.Name
		})
		return candidates[0]
	}

	if !fallbackByPrefix {
		return nil
	}

	for _, fn := range funcs {
		if fn == nil || fn.Recv != nil {
			continue
		}

		if ctorPrefixPriority(fn.Name.Name) == 0 {
			return fn
		}
	}

	return nil
}

func ctorPrefixPriority(name string) int {
	if strings.HasPrefix(name, "New") || strings.HasPrefix(name, "Initialize") || strings.HasPrefix(name, "Init") {
		return 0
	}

	return 1
}
