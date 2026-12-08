package parser

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func ParseFileAST(pathDir string) *ast.File {
	fset := token.NewFileSet()

	node, err := parser.ParseFile(fset, pathDir, nil, parser.AllErrors)
	if err != nil {
		log.Fatal(err)
	}

	return node
}

func ParseTypeAST(typeAST ast.Expr, filepath string) *ast.TypeSpec {
	var result *ast.TypeSpec

	node := ParseFileAST(filepath)
	// Walk the AST to find type declarations
	ast.Inspect(node, func(n ast.Node) bool {
		// Look for Type Specifications (e.g., type Name interface)
		typeSpec, ok := n.(*ast.TypeSpec)
		if !ok || result != nil {
			return true
		}

		switch typeAST.(type) {
		case *ast.InterfaceType:
			if _, ok := typeSpec.Type.(*ast.InterfaceType); ok {
				result = typeSpec
				fmt.Printf("- %s\n", typeSpec.Name.Name)
			}

		case *ast.StructType:
			if _, ok := typeSpec.Type.(*ast.StructType); ok {
				result = typeSpec
				fmt.Printf("- %s\n", typeSpec.Name.Name)
			}

		default:
			fmt.Println("Unknown type")
			return false
		}

		return true
	})

	return result
}

func ParseFuncAST(filepath string) []*ast.FuncDecl {
	var result []*ast.FuncDecl

	node := ParseFileAST(filepath)
	// Walk the AST to find func declarations
	ast.Inspect(node, func(n ast.Node) bool {
		// Look for Type Specifications (e.g., type Name interface)
		funcSpec, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}

		// fmt.Printf("- %s\n", funcSpec.Name)

		result = append(result, funcSpec)
		return true
	})

	return result
}

func ParseImportAST(filePath string) map[string]string {
	result := map[string]string{}

	node := ParseFileAST(filePath)
	ast.Inspect(node, func(n ast.Node) bool {
		// Check if the node is a General Declaration (import, const, var, type)
		if decl, ok := n.(*ast.GenDecl); ok && decl.Tok == token.IMPORT {
			for _, spec := range decl.Specs {
				if importSpec, ok := spec.(*ast.ImportSpec); ok {
					importPath, err := strconv.Unquote(importSpec.Path.Value)
					if err != nil {
						importPath = strings.Trim(importSpec.Path.Value, `"`)
					}
					result[importPath] = ""
					if importSpec.Name != nil {
						result[importPath] = importSpec.Name.Name
					}
				}
			}
		}
		return true
	})

	return result
}

func ParsePackageAST(filePath string) string {
	result := ""

	node := ParseFileAST(filePath)
	if node != nil && node.Name != nil {
		result = node.Name.Name
	}

	return result
}

// ParseDirPackageName returns the declared package name for non-test Go files in dirPath.
func ParseDirPackageName(dirPath string) string {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dirPath, func(info os.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, parser.PackageClauseOnly)
	if err != nil {
		return ""
	}
	for pkgName := range pkgs {
		return pkgName
	}
	return ""
}

// ParseModuleName reads the module path from go.mod in currentDir, falling back to the directory name.
func ParseModuleName(currentDir string) string {
	modPath := filepath.Join(currentDir, "go.mod")
	f, err := os.Open(modPath)
	if err != nil {
		return filepath.Base(currentDir)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}

	return filepath.Base(currentDir)
}
