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
	var structType *ast.StructType
	var structName string

	typeSpec := parser.ParseTypeAST(structType, filepath)
	if typeSpec == nil {
		return nil, ""
	}

	structName = typeSpec.Name.Name
	if st, ok := typeSpec.Type.(*ast.StructType); ok {
		structType = st
	}
	return structType, structName
}

func GetInterfaceType(filepath string) (*ast.InterfaceType, string) {
	var interfaceType *ast.InterfaceType

	typeSpec := parser.ParseTypeAST(interfaceType, filepath)
	if typeSpec == nil {
		return nil, ""
	}

	interfaceName := typeSpec.Name.Name
	if it, ok := typeSpec.Type.(*ast.InterfaceType); ok {
		interfaceType = it
	}

	return interfaceType, interfaceName
}

func readFieldListTypes(fields *ast.FieldList, result map[string]string) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		helper.ReadExprType(field.Type, result)
	}
}

// GetModelsFromInterface extracts selector types referenced in interface method signatures.
func GetModelsFromInterface(iface *ast.InterfaceType) map[string]string {
	result := map[string]string{}
	if iface == nil || iface.Methods == nil {
		return result
	}

	for _, method := range iface.Methods.List {
		fnType, ok := method.Type.(*ast.FuncType)
		if !ok {
			continue
		}
		readFieldListTypes(fnType.Params, result)
		readFieldListTypes(fnType.Results, result)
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

// FindConstructorFunc locates the constructor function returning interfaceName or *structName,
// or falling back to New*/Initialize*/Init* naming.
func FindConstructorFunc(funcs []*ast.FuncDecl, interfaceName, structName string) *ast.FuncDecl {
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
				if (interfaceName != "" && ident.Name == interfaceName) ||
					(structName != "" && ident.Name == structName) {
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
