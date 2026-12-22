package resolver

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
)

const (
	tierExplicit = 0
	tierManual   = 1
	tierAutoScan = 2
)

// MockEntry describes a discovered mock struct and its optional constructor.
type MockEntry struct {
	InterfaceName string
	TypeName      string
	ImportPath    string
	PkgName       string
	Dir           string
	CtorName      string
	Tier          int
	Methods       map[string]models.MockMethodSig
}

// MockIndex maps interface names to candidate mock implementations ranked by tier and locality.
type MockIndex struct {
	rootAbs string
	mainPkg string
	entries map[string][]MockEntry
}

var skippedScanDirs = map[string]bool{
	".git":         true,
	"vendor":       true,
	"node_modules": true,
	"tests":        true,
	"testdata":     true,
}

// BuildMockIndex indexes manual -mocks inputs and, when ScanMocks is true, any directory named "mocks".
func BuildMockIndex(cfg models.GenConfig) (*MockIndex, error) {
	rootAbs, err := filepath.Abs(cfg.CurrentDir)
	if err != nil {
		return nil, fmt.Errorf("resolve module root %s: %w", cfg.CurrentDir, err)
	}

	idx := &MockIndex{
		rootAbs: rootAbs,
		mainPkg: cfg.MainPkg,
		entries: map[string][]MockEntry{},
	}

	for _, raw := range cfg.MockInputs {
		if err := idx.addManualInput(raw); err != nil {
			return nil, err
		}
	}

	if cfg.ScanMocks {
		if err := idx.autoScanMocks(); err != nil {
			return nil, err
		}
	}

	return idx, nil
}

// Lookup returns the highest-ranked mock for ifaceName relative to ifaceImportPath.
func (idx *MockIndex) Lookup(ifaceName, ifaceImportPath string) (MockEntry, bool) {
	return idx.LookupWithMaxTier(ifaceName, ifaceImportPath, tierAutoScan)
}

// LookupExplicit returns a tier-0 explicitly mapped mock for ifaceName, if configured.
func (idx *MockIndex) LookupExplicit(ifaceName string) (MockEntry, bool) {
	return idx.LookupWithMaxTier(ifaceName, "", tierExplicit)
}

// LookupWithMaxTier returns the highest-ranked mock for ifaceName with Tier <= maxTier.
func (idx *MockIndex) LookupWithMaxTier(ifaceName, ifaceImportPath string, maxTier int) (MockEntry, bool) {
	if idx == nil {
		return MockEntry{}, false
	}
	var filtered []MockEntry
	for _, e := range idx.entries[ifaceName] {
		if e.Tier <= maxTier {
			filtered = append(filtered, e)
		}
	}
	if len(filtered) == 0 {
		return MockEntry{}, false
	}
	return idx.pickBest(filtered, ifaceImportPath), true
}

func (idx *MockIndex) addManualInput(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	ifaceName := ""
	pathPart := trimmed
	if eq := strings.IndexByte(trimmed, '='); eq >= 0 {
		ifaceName = strings.TrimSpace(trimmed[:eq])
		pathPart = strings.TrimSpace(trimmed[eq+1:])
		if ifaceName == "" || pathPart == "" {
			return fmt.Errorf("invalid -mocks mapping %q: expected InterfaceName=path", raw)
		}
	}

	absPath, st, err := idx.validateMockPath(pathPart)
	if err != nil {
		return err
	}

	var found []MockEntry
	if st.IsDir() {
		found = idx.scanDirMocks(absPath, tierManual)
	} else {
		found = idx.scanFileMocks(absPath, tierManual)
	}

	if ifaceName == "" {
		for _, entry := range found {
			idx.addEntry(entry)
		}
		return nil
	}

	chosen, err := pickExplicitMock(ifaceName, pathPart, found)
	if err != nil {
		return err
	}
	chosen.InterfaceName = ifaceName
	chosen.Tier = tierExplicit
	idx.addEntry(chosen)
	return nil
}

func (idx *MockIndex) validateMockPath(pathPart string) (string, os.FileInfo, error) {
	absPath := pathPart
	if !filepath.IsAbs(absPath) {
		absPath = filepath.Join(idx.rootAbs, absPath)
	}
	absPath = filepath.Clean(absPath)

	rel, err := filepath.Rel(idx.rootAbs, absPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", nil, fmt.Errorf("mock path %s is outside module root %s", pathPart, idx.rootAbs)
	}

	st, err := os.Stat(absPath)
	if err != nil {
		return "", nil, fmt.Errorf("mock path %s: %w", pathPart, err)
	}
	return absPath, st, nil
}

func (idx *MockIndex) autoScanMocks() error {
	return filepath.WalkDir(idx.rootAbs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if p != idx.rootAbs && skippedScanDirs[name] {
			return filepath.SkipDir
		}
		if name == "mocks" {
			for _, entry := range idx.scanDirMocks(p, tierAutoScan) {
				idx.addEntry(entry)
			}
			return filepath.SkipDir
		}
		return nil
	})
}

func (idx *MockIndex) addEntry(entry MockEntry) {
	idx.entries[entry.InterfaceName] = append(idx.entries[entry.InterfaceName], entry)
}

func (idx *MockIndex) scanDirMocks(dir string, tier int) []MockEntry {
	files := parseNonTestGoFiles(dir)
	if len(files) == 0 {
		return nil
	}
	ctors := collectMockCtors(files)
	methods := collectMockMethods(files, idx.mainPkg, idx.rootAbs)
	impPath := idx.importPathForDir(dir)
	return extractMocksFromFiles(files, dir, impPath, ctors, methods, tier)
}

func (idx *MockIndex) scanFileMocks(filePath string, tier int) []MockEntry {
	dir := filepath.Dir(filePath)
	dirFiles := parseNonTestGoFiles(dir)
	ctors := collectMockCtors(dirFiles)
	methods := collectMockMethods(dirFiles, idx.mainPkg, idx.rootAbs)

	fset := token.NewFileSet()
	node, err := goparser.ParseFile(fset, filePath, nil, goparser.AllErrors)
	if err != nil || node == nil {
		return nil
	}
	impPath := idx.importPathForDir(dir)
	return extractMocksFromFiles([]*ast.File{node}, dir, impPath, ctors, methods, tier)
}

func (idx *MockIndex) importPathForDir(dir string) string {
	rel, err := filepath.Rel(idx.rootAbs, dir)
	if err != nil || rel == "." {
		return idx.mainPkg
	}
	return idx.mainPkg + "/" + filepath.ToSlash(rel)
}

func (idx *MockIndex) pickBest(candidates []MockEntry, ifaceImportPath string) MockEntry {
	sorted := make([]MockEntry, len(candidates))
	copy(sorted, candidates)

	ifaceDir := idx.dirForImportPath(ifaceImportPath)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Tier != sorted[j].Tier {
			return sorted[i].Tier < sorted[j].Tier
		}
		ri := idx.localityRank(sorted[i], ifaceDir)
		rj := idx.localityRank(sorted[j], ifaceDir)
		if ri != rj {
			return ri < rj
		}
		if sorted[i].ImportPath != sorted[j].ImportPath {
			return sorted[i].ImportPath < sorted[j].ImportPath
		}
		return sorted[i].TypeName < sorted[j].TypeName
	})
	return sorted[0]
}

func (idx *MockIndex) dirForImportPath(impPath string) string {
	dir, ok := helper.LocalDirForImport(idx.rootAbs, idx.mainPkg, impPath)
	if !ok {
		return ""
	}
	return dir
}

func (idx *MockIndex) localityRank(entry MockEntry, ifaceDir string) int {
	if ifaceDir != "" && isSubpath(entry.Dir, ifaceDir) {
		return 0
	}
	if entry.ImportPath == idx.mainPkg+"/mocks" {
		return 1
	}
	return 2
}

func isSubpath(target, parent string) bool {
	rel, err := filepath.Rel(parent, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func pickExplicitMock(ifaceName, pathPart string, found []MockEntry) (MockEntry, error) {
	if len(found) == 0 {
		return MockEntry{}, fmt.Errorf("no mock struct found in %s for interface %s", pathPart, ifaceName)
	}
	for _, entry := range found {
		if entry.TypeName == ifaceName || entry.TypeName == "Mock"+ifaceName {
			return entry, nil
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	names := make([]string, 0, len(found))
	for _, entry := range found {
		names = append(names, entry.TypeName)
	}
	sort.Strings(names)
	return MockEntry{}, fmt.Errorf("ambiguous mock mapping %s=%s: found multiple mock structs (%s)", ifaceName, pathPart, strings.Join(names, ", "))
}

func parseNonTestGoFiles(dir string) []*ast.File {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		node, err := goparser.ParseFile(fset, filepath.Join(dir, name), nil, goparser.AllErrors)
		if err != nil || node == nil {
			continue
		}
		files = append(files, node)
	}
	return files
}

func collectMockCtors(files []*ast.File) map[string]string {
	ctors := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Type == nil {
				continue
			}
			if !strings.HasPrefix(fn.Name.Name, "New") || countFieldList(fn.Type.Params) != 1 {
				continue
			}
			retType := firstPointerResultName(fn.Type.Results)
			if retType != "" && fn.Name.Name == "New"+retType {
				ctors[retType] = fn.Name.Name
			}
		}
	}
	return ctors
}

func extractMocksFromFiles(
	files []*ast.File,
	dir, impPath string,
	ctors map[string]string,
	methodsByType map[string]map[string]models.MockMethodSig,
	tier int,
) []MockEntry {
	var result []MockEntry
	for _, file := range files {
		pkgName := ""
		if file.Name != nil {
			pkgName = file.Name.Name
		}
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.TYPE {
				continue
			}
			for _, spec := range genDecl.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || strings.Contains(ts.Name.Name, "_") {
					continue
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok || !embedsTestifyMock(st) {
					continue
				}
				typeName := ts.Name.Name
				result = append(result, MockEntry{
					InterfaceName: deriveInterfaceName(typeName),
					TypeName:      typeName,
					ImportPath:    impPath,
					PkgName:       pkgName,
					Dir:           dir,
					CtorName:      ctors[typeName],
					Tier:          tier,
					Methods:       methodsByType[typeName],
				})
			}
		}
	}
	return result
}

func collectMockMethods(files []*ast.File, mainPkg, rootAbs string) map[string]map[string]models.MockMethodSig {
	byType := map[string]map[string]models.MockMethodSig{}
	for _, file := range files {
		fileImports := parser.ExtractImportsFromAST(file)
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 || fn.Type == nil {
				continue
			}
			methodName := fn.Name.Name
			if methodName == "EXPECT" || !token.IsExported(methodName) {
				continue
			}
			recvType := receiverTypeName(fn.Recv.List[0].Type)
			if recvType == "" || strings.Contains(recvType, "_") {
				continue
			}
			if byType[recvType] == nil {
				byType[recvType] = map[string]models.MockMethodSig{}
			}
			sig := models.MockMethodSig{Name: methodName}
			for _, p := range expandParams(fn.Type.Params) {
				sig.Params = append(sig.Params, ParseTypeRef(p.expr, fileImports, mainPkg, rootAbs))
			}
			for _, r := range expandParams(fn.Type.Results) {
				sig.Results = append(sig.Results, ParseTypeRef(r.expr, fileImports, mainPkg, rootAbs))
			}
			byType[recvType][methodName] = sig
		}
	}
	return byType
}

func receiverTypeName(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}

// ParseTypeRef converts an AST type expression into a resolved MockTypeRef.
func ParseTypeRef(expr ast.Expr, imports map[string]string, mainPkg, rootAbs string) models.MockTypeRef {
	var ref models.MockTypeRef
	if expr == nil {
		return ref
	}
	if star, ok := expr.(*ast.StarExpr); ok {
		ref.IsPtr = true
		expr = star.X
	}
	if arr, ok := expr.(*ast.ArrayType); ok {
		ref.IsSlice = true
		expr = arr.Elt
		if innerStar, ok := expr.(*ast.StarExpr); ok {
			ref.IsPtr = true
			expr = innerStar.X
		}
	}

	switch t := expr.(type) {
	case *ast.Ident:
		if t.Name == "error" {
			ref.IsError = true
		} else {
			ref.BuiltinName = t.Name
		}
	case *ast.SelectorExpr:
		ident, ok := t.X.(*ast.Ident)
		if !ok {
			return ref
		}
		ref.PkgName = ident.Name
		ref.TypeName = t.Sel.Name
		impPath, impAlias := parser.ResolvePkgImport(ident.Name, imports, mainPkg, rootAbs)
		ref.ImportPath = impPath
		ref.ImportAlias = impAlias
		if (impPath == "context" || ident.Name == "context") && t.Sel.Name == "Context" {
			ref.IsContext = true
		}
	case *ast.FuncType:
		if isGormTxFunc(t, imports, mainPkg, rootAbs) {
			ref.IsGormTxFn = true
		}
	}
	return ref
}

func isGormTxFunc(fnType *ast.FuncType, imports map[string]string, mainPkg, rootAbs string) bool {
	params := expandParams(fnType.Params)
	results := expandParams(fnType.Results)
	if len(params) != 1 || len(results) != 1 {
		return false
	}
	pRef := ParseTypeRef(params[0].expr, imports, mainPkg, rootAbs)
	rRef := ParseTypeRef(results[0].expr, imports, mainPkg, rootAbs)
	return pRef.IsPtr && pRef.ImportPath == "gorm.io/gorm" && pRef.TypeName == "DB" && rRef.IsError
}

func embedsTestifyMock(st *ast.StructType) bool {
	if st.Fields == nil {
		return false
	}
	for _, field := range st.Fields.List {
		if len(field.Names) != 0 {
			continue
		}
		if sel, ok := field.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Mock" {
			return true
		}
	}
	return false
}

func deriveInterfaceName(typeName string) string {
	if strings.HasPrefix(typeName, "Mock") && len(typeName) > 4 {
		r, _ := utf8.DecodeRuneInString(typeName[4:])
		if unicode.IsUpper(r) {
			return typeName[4:]
		}
	}
	return typeName
}

func countFieldList(fl *ast.FieldList) int {
	if fl == nil {
		return 0
	}
	total := 0
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			total++
		} else {
			total += len(f.Names)
		}
	}
	return total
}

func firstPointerResultName(fl *ast.FieldList) string {
	if fl == nil || len(fl.List) == 0 {
		return ""
	}
	star, ok := fl.List[0].Type.(*ast.StarExpr)
	if !ok {
		return ""
	}
	ident, ok := star.X.(*ast.Ident)
	if !ok {
		return ""
	}
	return ident.Name
}

// mockPackageAlias computes the desired import alias for a mock package.
func mockPackageAlias(entry MockEntry, mainPkg string) string {
	if mainPkg != "" && entry.ImportPath == mainPkg+"/mocks" {
		return "mocks"
	}
	if filepath.Base(entry.Dir) == "mocks" || entry.PkgName == "mocks" {
		parent := filepath.Base(filepath.Dir(entry.Dir))
		return lowerCamel(parent) + "Mock"
	}
	if entry.PkgName != "" {
		return entry.PkgName
	}
	return "mocks"
}
