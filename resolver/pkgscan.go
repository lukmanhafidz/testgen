package resolver

import (
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PackageInfo holds parsed AST metadata for a local package inside the module.
type PackageInfo struct {
	ImportPath  string
	Dir         string
	Name        string
	Types       map[string]*ast.TypeSpec
	Funcs       []*ast.FuncDecl
	FuncImports map[*ast.FuncDecl]map[string]string
}

// PackageLoader parses and caches local Go packages within a module root.
type PackageLoader struct {
	rootAbs string
	mainPkg string
	cache   map[string]*PackageInfo
}

// NewPackageLoader returns a loader rooted at currentDir for module mainPkg.
func NewPackageLoader(currentDir, mainPkg string) *PackageLoader {
	rootAbs, err := filepath.Abs(currentDir)
	if err != nil {
		rootAbs = filepath.Clean(currentDir)
	}
	return &PackageLoader{
		rootAbs: rootAbs,
		mainPkg: mainPkg,
		cache:   map[string]*PackageInfo{},
	}
}

// Load parses and caches the local package matching importPath, returning nil for non-local or missing packages.
func (l *PackageLoader) Load(importPath string) *PackageInfo {
	if importPath == "" {
		return nil
	}
	if cached, ok := l.cache[importPath]; ok {
		return cached
	}

	dir, ok := l.localDir(importPath)
	if !ok {
		l.cache[importPath] = nil
		return nil
	}

	info := parsePackageDir(dir, importPath)
	l.cache[importPath] = info
	return info
}

func (l *PackageLoader) localDir(importPath string) (string, bool) {
	if l.mainPkg == "" || !strings.HasPrefix(importPath, l.mainPkg+"/") {
		return "", false
	}
	rel := strings.TrimPrefix(importPath, l.mainPkg+"/")
	dir := filepath.Join(l.rootAbs, filepath.FromSlash(rel))
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return "", false
	}
	return dir, true
}

func parsePackageDir(dir, importPath string) *PackageInfo {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	fset := token.NewFileSet()
	info := &PackageInfo{
		ImportPath:  importPath,
		Dir:         dir,
		Types:       map[string]*ast.TypeSpec{},
		FuncImports: map[*ast.FuncDecl]map[string]string{},
	}

	parsedAny := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		filePath := filepath.Join(dir, name)
		fileNode, err := goparser.ParseFile(fset, filePath, nil, goparser.AllErrors)
		if err != nil || fileNode == nil {
			continue
		}
		parsedAny = true
		if info.Name == "" && fileNode.Name != nil {
			info.Name = fileNode.Name.Name
		}
		fileImports := extractImportsFromFile(fileNode)
		collectFileDecls(fileNode, fileImports, info)
	}

	if !parsedAny {
		return nil
	}
	return info
}

func collectFileDecls(fileNode *ast.File, fileImports map[string]string, info *PackageInfo) {
	for _, decl := range fileNode.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				if ts, ok := spec.(*ast.TypeSpec); ok {
					info.Types[ts.Name.Name] = ts
				}
			}
		case *ast.FuncDecl:
			info.Funcs = append(info.Funcs, d)
			info.FuncImports[d] = fileImports
		}
	}
}

func extractImportsFromFile(node *ast.File) map[string]string {
	result := map[string]string{}
	for _, decl := range node.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.IMPORT {
			continue
		}
		for _, spec := range genDecl.Specs {
			impSpec, ok := spec.(*ast.ImportSpec)
			if !ok {
				continue
			}
			impPath, err := strconv.Unquote(impSpec.Path.Value)
			if err != nil {
				impPath = strings.Trim(impSpec.Path.Value, `"`)
			}
			alias := ""
			if impSpec.Name != nil {
				alias = impSpec.Name.Name
			}
			result[impPath] = alias
		}
	}
	return result
}
