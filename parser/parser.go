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

// ExtractTypeFromAST finds the first interface or struct TypeSpec matching typeAST in node.
func ExtractTypeFromAST(typeAST ast.Expr, node *ast.File) *ast.TypeSpec {
	var result *ast.TypeSpec

	ast.Inspect(node, func(n ast.Node) bool {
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

// ExtractFuncsFromAST collects all function declarations in node.
func ExtractFuncsFromAST(node *ast.File) []*ast.FuncDecl {
	var result []*ast.FuncDecl

	ast.Inspect(node, func(n ast.Node) bool {
		funcSpec, ok := n.(*ast.FuncDecl)
		if !ok {
			return true
		}

		result = append(result, funcSpec)
		return true
	})

	return result
}

// ExtractImportsFromAST extracts import path -> alias pairs from node.
func ExtractImportsFromAST(node *ast.File) map[string]string {
	result := map[string]string{}

	ast.Inspect(node, func(n ast.Node) bool {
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

// ParseImportAST parses filePath and returns its import path -> alias map.
func ParseImportAST(filePath string) map[string]string {
	return ExtractImportsFromAST(ParseFileAST(filePath))
}

// ExtractPackageFromAST returns the declared package name of node.
func ExtractPackageFromAST(node *ast.File) string {
	if node != nil && node.Name != nil {
		return node.Name.Name
	}

	return ""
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

		if dir, ok := helper.LocalDirForImport(CurrentDir, MainPkg, importPath); ok {
			if ParseDirPackageName(dir) == pkgName {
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
			mv.ImportAlias = matchedAlias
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
