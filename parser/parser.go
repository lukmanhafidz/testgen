package parser

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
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

// ParseModuleName reads the module path from go.mod in CurrentDir, falling back to the directory name.
func ParseModuleName(CurrentDir string) string {
	modPath := filepath.Join(CurrentDir, "go.mod")
	f, err := os.Open(modPath)
	if err != nil {
		return filepath.Base(CurrentDir)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}

	return filepath.Base(CurrentDir)
}

func ResolvePkgImport(pkgName string, imports map[string]string, MainPkg, CurrentDir string) (string, string) {
	importAliasMap := map[string]bool{}
	for _, importAlias := range imports {
		if importAlias != "" {
			importAliasMap[importAlias] = true
		}
	}

	for importPath, importAlias := range imports {
		if importAlias == pkgName {
			return importPath, importAlias
		}
	}

	for importPath, importAlias := range imports {
		if importAlias != "" {
			continue
		}
		if path.Base(importPath) == pkgName && !importAliasMap[pkgName] {
			return importPath, ""
		}
		if strings.HasPrefix(importPath, MainPkg+"/") {
			relDir := strings.TrimPrefix(importPath, MainPkg+"/")
			if ParseDirPackageName(filepath.Join(CurrentDir, filepath.FromSlash(relDir))) == pkgName {
				return importPath, ""
			}
		}
	}

	return "", ""
}

func ResolveModelImports(
	modelVars []models.ModelVar,
	FileImportsByPath map[string]map[string]string,
	MergedImports map[string]string,
	MainPkg, CurrentDir string,
	files ...*jen.File,
) []models.ModelVar {
	resolved := make([]models.ModelVar, 0, len(modelVars))
	for _, mv := range modelVars {
		var matchedPath, matchedAlias string
		if mv.SourceFile != "" {
			if srcImports, ok := FileImportsByPath[mv.SourceFile]; ok {
				matchedPath, matchedAlias = ResolvePkgImport(mv.PkgName, srcImports, MainPkg, CurrentDir)
			}
		}
		if matchedPath == "" {
			matchedPath, matchedAlias = ResolvePkgImport(mv.PkgName, MergedImports, MainPkg, CurrentDir)
		}

		if matchedPath != "" {
			if helper.IsExcludedLibrary(matchedPath) {
				continue
			}
			mv.ImportPath = matchedPath
			for _, f := range files {
				if matchedAlias != "" {
					f.ImportAlias(matchedPath, matchedAlias)
				} else {
					f.ImportName(matchedPath, mv.PkgName)
				}
			}
			resolved = append(resolved, mv)
			continue
		}

		if helper.IsExcludedLibraryName(mv.PkgName) {
			continue
		}

		// Keep unresolved non-library model packages (e.g. partial snippet files without full imports)
		mv.ImportPath = ""
		resolved = append(resolved, mv)
	}
	return resolved
}

// ResolveConfigImports resolves helper and constants import paths and aliases from scanned imports.
func ResolveConfigImports(cfg *models.GenConfig, mergedImports map[string]string) {
	paths := make([]string, 0, len(mergedImports))
	for impPath := range mergedImports {
		paths = append(paths, impPath)
	}
	sort.Strings(paths)

	var matchedHelperPath, matchedHelperAlias string
	var matchedConstPath, matchedConstAlias string

	for _, impPath := range paths {
		alias := mergedImports[impPath]
		base := path.Base(impPath)
		lowerAlias := strings.ToLower(alias)
		isLocal := cfg.MainPkg != "" && strings.HasPrefix(impPath, cfg.MainPkg+"/")

		if base == "helper" || base == "helpers" || strings.Contains(lowerAlias, "helper") {
			if matchedHelperPath == "" || isLocal {
				matchedHelperPath = impPath
				matchedHelperAlias = alias
			}
		}

		if base == "constant" || base == "constants" || strings.Contains(lowerAlias, "constant") {
			if matchedConstPath == "" || isLocal {
				matchedConstPath = impPath
				matchedConstAlias = alias
			}
		}
	}

	if matchedHelperPath != "" {
		cfg.HelperPath = matchedHelperPath
		cfg.HelperAlias = matchedHelperAlias
	}
	if matchedConstPath != "" {
		cfg.ConstantsPath = matchedConstPath
		cfg.ConstantsAlias = matchedConstAlias
	}
}
