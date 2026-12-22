package resolver

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"

	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/parser"
)

// PackageInfo holds parsed AST metadata for a local package inside the module.
type PackageInfo struct {
	ImportPath  string
	Dir         string
	Name        string
	Types       map[string]*ast.TypeSpec
	TypeImports map[string]map[string]string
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
	dir, ok := helper.LocalDirForImport(l.rootAbs, l.mainPkg, importPath)
	if !ok {
		return "", false
	}

	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return "", false
	}

	return dir, true
}

func parsePackageDir(dir, importPath string) *PackageInfo {
	files := parseNonTestGoFiles(dir)
	if len(files) == 0 {
		return nil
	}

	info := &PackageInfo{
		ImportPath:  importPath,
		Dir:         dir,
		Types:       map[string]*ast.TypeSpec{},
		TypeImports: map[string]map[string]string{},
		FuncImports: map[*ast.FuncDecl]map[string]string{},
	}

	for _, fileNode := range files {
		if info.Name == "" && fileNode.Name != nil {
			info.Name = fileNode.Name.Name
		}

		fileImports := parser.ExtractImportsFromAST(fileNode)
		collectFileDecls(fileNode, fileImports, info)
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
					info.TypeImports[ts.Name.Name] = fileImports
				}
			}
		case *ast.FuncDecl:
			info.Funcs = append(info.Funcs, d)
			info.FuncImports[d] = fileImports
		}
	}
}
