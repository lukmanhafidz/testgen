package getters

import (
	"go/ast"
	"strings"

	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/parser"
)

func GetFuncType(filepath string) []*ast.FuncDecl {
	return parser.ParseFuncAST(filepath)
}

func GetStructType(filepath string) (*ast.StructType, string) {
	var StructType *ast.StructType
	var StructName string

	typeSpec := parser.ParseTypeAST(StructType, filepath)
	if typeSpec == nil {
		return nil, ""
	}

	StructName = typeSpec.Name.Name
	if st, ok := typeSpec.Type.(*ast.StructType); ok {
		StructType = st
	}
	return StructType, StructName
}

func GetInterfaceType(filepath string) (*ast.InterfaceType, string) {
	var InterfaceType *ast.InterfaceType

	typeSpec := parser.ParseTypeAST(InterfaceType, filepath)
	if typeSpec == nil {
		return nil, ""
	}

	InterfaceName := typeSpec.Name.Name
	if it, ok := typeSpec.Type.(*ast.InterfaceType); ok {
		InterfaceType = it
	}

	return InterfaceType, InterfaceName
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

// GetModelsFromInterface extracts selector types referenced in interface method signatures.
func GetModelsFromInterface(iface *ast.InterfaceType) map[string]string {
	result := map[string]string{}
	if iface == nil || iface.Methods == nil {
		return result
	}

	for _, method := range iface.Methods.List {
		for k, v := range GetInterfaceMethodModels(method) {
			result[k] = v
		}
	}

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

// FindConstructorFunc locates the constructor function returning InterfaceName or *StructName,
// or falling back to New*/Initialize*/Init* naming.
func FindConstructorFunc(funcs []*ast.FuncDecl, InterfaceName, StructName string) *ast.FuncDecl {
	for _, fn := range funcs {
		if fn == nil || fn.Recv != nil || fn.Type == nil || fn.Type.Results == nil {
			continue
		}
		for _, res := range fn.Type.Results.List {
			expr := res.Type
			if star, ok := expr.(*ast.StarExpr); ok {
				expr = star.X
			}
			if ident, ok := expr.(*ast.Ident); ok {
				if (InterfaceName != "" && ident.Name == InterfaceName) ||
					(StructName != "" && ident.Name == StructName) {
					return fn
				}
			}
		}
	}

	for _, fn := range funcs {
		if fn == nil || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		if strings.HasPrefix(name, "New") || strings.HasPrefix(name, "Initialize") || strings.HasPrefix(name, "Init") {
			return fn
		}
	}

	return nil
}
