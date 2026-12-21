package resolver

import (
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
)

// DepKind classifies how a constructor dependency should be constructed.
type DepKind int

const (
	KindProvider DepKind = iota
	KindMock
	KindAggregate
	KindValue
	KindMissingMock
)

const maxDepDepth = 5

// DepNode represents a resolved node in a constructor dependency graph.
type DepNode struct {
	Kind           DepKind
	TypeKey        string
	ImportPath     string
	PkgAlias       string
	SourceAlias    string
	TypeName       string
	IsPtr          bool
	IsGormDB       bool
	RawExpr        ast.Expr
	VarName        string
	Children       []*DepNode
	CtorImportPath string
	CtorName       string
	Mock           MockEntry
	IsTopLevel     bool
}

type depResolver struct {
	cfg           models.GenConfig
	loader        *PackageLoader
	mockIndex     *MockIndex
	nodesByKey    map[string]*DepNode
	visiting      map[string]bool
	usedVarNames  map[string]bool
	fieldNamesMap map[string][]string
}

type paramSpec struct {
	name string
	expr ast.Expr
}

func newDepResolver(cfg models.GenConfig, bundle *models.UsecaseBundle, idx *MockIndex) *depResolver {
	r := &depResolver{
		cfg:           cfg,
		loader:        NewPackageLoader(cfg.CurrentDir, cfg.MainPkg),
		mockIndex:     idx,
		nodesByKey:    map[string]*DepNode{},
		visiting:      map[string]bool{},
		usedVarNames:  map[string]bool{},
		fieldNamesMap: map[string][]string{},
	}
	r.indexStructFields(bundle)
	return r
}

func (r *depResolver) indexStructFields(bundle *models.UsecaseBundle) {
	if bundle == nil || bundle.StructType == nil || bundle.StructType.Fields == nil {
		return
	}
	for _, field := range bundle.StructType.Fields.List {
		key, _, _, _, _, _ := r.describeType(field.Type, bundle.MergedImports, r.cfg.UsecaseImportPath)
		if key == "" {
			continue
		}
		for _, ident := range field.Names {
			r.fieldNamesMap[key] = append(r.fieldNamesMap[key], ident.Name)
		}
	}
}

func (r *depResolver) resolveTopLevel(bundle *models.UsecaseBundle) []*DepNode {
	if bundle.FuncConsDecl == nil || bundle.FuncConsDecl.Type == nil {
		return nil
	}
	params := expandParams(bundle.FuncConsDecl.Type.Params)
	top := make([]*DepNode, 0, len(params))

	for _, p := range params {
		node := r.resolveParam(p.expr, bundle.MergedImports, r.cfg.UsecaseImportPath, 0)
		if node == nil {
			continue
		}
		node.IsTopLevel = true
		if node.VarName == "" {
			node.VarName = r.pickTopLevelName(node, p.name)
		}
		top = append(top, node)
	}
	r.assignNestedNames(top)
	return top
}

func (r *depResolver) resolveParam(expr ast.Expr, imports map[string]string, ctxImportPath string, depth int) *DepNode {
	if expr == nil {
		return nil
	}
	if _, isEllipsis := expr.(*ast.Ellipsis); isEllipsis {
		return nil
	}

	typeKey, impPath, pkgAlias, srcAlias, typeName, isPtr := r.describeType(expr, imports, ctxImportPath)
	if typeKey == "" {
		return &DepNode{
			Kind:     KindValue,
			TypeKey:  "",
			RawExpr:  expr,
			TypeName: "value",
		}
	}

	if existing, ok := r.nodesByKey[typeKey]; ok {
		return existing
	}

	node := &DepNode{
		TypeKey:     typeKey,
		ImportPath:  impPath,
		PkgAlias:    pkgAlias,
		SourceAlias: srcAlias,
		TypeName:    typeName,
		IsPtr:       isPtr,
		RawExpr:     expr,
	}

	if spec, ok := LookupProvider(typeKey); ok {
		node.Kind = KindProvider
		node.IsGormDB = spec.IsGormDB
		r.nodesByKey[typeKey] = node
		return node
	}

	if r.visiting[typeKey] || depth >= maxDepDepth {
		fmt.Fprintf(os.Stderr, "warning: dependency cycle or max depth reached for %s; using zero value\n", typeKey)
		node.Kind = KindValue
		return node
	}

	r.visiting[typeKey] = true
	defer delete(r.visiting, typeKey)

	r.classifyNode(node, depth)
	r.nodesByKey[typeKey] = node
	return node
}

func (r *depResolver) classifyNode(node *DepNode, depth int) {
	if mockEntry, ok := r.mockIndex.LookupExplicit(node.TypeName); ok {
		node.Kind = KindMock
		node.Mock = mockEntry
		return
	}

	pkgInfo := r.loader.Load(node.ImportPath)
	ifaceType, isIface := lookupPackageInterface(pkgInfo, node.TypeName)

	if isIface || pkgInfo == nil {
		if mockEntry, ok := r.mockIndex.LookupWithMaxTier(node.TypeName, node.ImportPath, tierManual); ok {
			node.Kind = KindMock
			node.Mock = mockEntry
			return
		}
	}

	if isIface && pkgInfo != nil {
		if ctor := findPackageConstructor(pkgInfo, node.TypeName); ctor != nil && r.isAggregateInterface(pkgInfo, ifaceType, ctor, node.TypeName) {
			r.expandAggregate(node, pkgInfo, ctor, depth)
			return
		}
	}

	if isIface || pkgInfo == nil {
		if mockEntry, ok := r.mockIndex.Lookup(node.TypeName, node.ImportPath); ok {
			node.Kind = KindMock
			node.Mock = mockEntry
			return
		}
	}

	if pkgInfo != nil {
		if ctor := findPackageConstructor(pkgInfo, node.TypeName); ctor != nil {
			if isIface {
				fmt.Fprintf(os.Stderr, "note: no mock found for %s; expanding constructor %s.%s (pass -mocks to mock it)\n",
					node.TypeKey, pkgInfo.Name, ctor.Name.Name)
			}
			r.expandAggregate(node, pkgInfo, ctor, depth)
			return
		}
	}

	if isIface {
		fmt.Fprintf(os.Stderr, "warning: no mock found for %s; pass it with -mocks\n", node.TypeKey)
		node.Kind = KindMissingMock
		return
	}

	node.Kind = KindValue
}

func (r *depResolver) expandAggregate(node *DepNode, pkgInfo *PackageInfo, ctor *ast.FuncDecl, depth int) {
	node.Kind = KindAggregate
	node.CtorImportPath = pkgInfo.ImportPath
	node.CtorName = ctor.Name.Name
	childImports := pkgInfo.FuncImports[ctor]
	for _, p := range expandParams(ctor.Type.Params) {
		child := r.resolveParam(p.expr, childImports, pkgInfo.ImportPath, depth+1)
		if child != nil {
			node.Children = append(node.Children, child)
		}
	}
}

func lookupPackageInterface(pkgInfo *PackageInfo, typeName string) (*ast.InterfaceType, bool) {
	if pkgInfo == nil {
		return nil, false
	}
	ts, ok := pkgInfo.Types[typeName]
	if !ok {
		return nil, false
	}
	ifaceType, isIface := ts.Type.(*ast.InterfaceType)
	return ifaceType, isIface
}

func (r *depResolver) isAggregateInterface(pkgInfo *PackageInfo, ifaceType *ast.InterfaceType, ctor *ast.FuncDecl, selfTypeName string) bool {
	if pkgInfo == nil || ctor == nil || ctor.Type == nil {
		return false
	}
	childImports := pkgInfo.FuncImports[ctor]
	pureGetters := isPureGetterInterface(ifaceType)

	for _, p := range expandParams(ctor.Type.Params) {
		_, childImpPath, _, _, childTypeName, _ := r.describeType(p.expr, childImports, pkgInfo.ImportPath)
		if childTypeName == "" {
			continue
		}
		if childImpPath == pkgInfo.ImportPath && childTypeName == selfTypeName {
			continue
		}
		childMock, hasMock := r.mockIndex.Lookup(childTypeName, childImpPath)
		if !hasMock {
			continue
		}
		if strings.HasPrefix(childImpPath, pkgInfo.ImportPath+"/") || childMock.Tier <= tierManual || pureGetters {
			return true
		}
	}
	return false
}

func isPureGetterInterface(ifaceType *ast.InterfaceType) bool {
	if ifaceType == nil || ifaceType.Methods == nil || len(ifaceType.Methods.List) == 0 {
		return false
	}
	for _, field := range ifaceType.Methods.List {
		fnType, ok := field.Type.(*ast.FuncType)
		if !ok {
			return false
		}
		if countFieldList(fnType.Params) != 0 || countFieldList(fnType.Results) != 1 {
			return false
		}
	}
	return true
}

func (r *depResolver) describeType(expr ast.Expr, imports map[string]string, ctxImportPath string) (typeKey, impPath, pkgAlias, srcAlias, typeName string, isPtr bool) {
	if star, ok := expr.(*ast.StarExpr); ok {
		isPtr = true
		expr = star.X
	}

	switch t := expr.(type) {
	case *ast.SelectorExpr:
		ident, ok := t.X.(*ast.Ident)
		if !ok {
			return "", "", "", "", "", isPtr
		}
		pkgAlias = ident.Name
		typeName = t.Sel.Name
		impPath, srcAlias = parser.ResolvePkgImport(pkgAlias, imports, r.cfg.MainPkg, r.cfg.CurrentDir)
		if impPath == "" {
			impPath = pkgAlias
		}
	case *ast.Ident:
		if !token.IsExported(t.Name) {
			return "", "", "", "", "", isPtr
		}
		impPath = ctxImportPath
		typeName = t.Name
	default:
		return "", "", "", "", "", isPtr
	}

	prefix := ""
	if isPtr {
		prefix = "*"
	}
	typeKey = prefix + impPath + "." + typeName
	return typeKey, impPath, pkgAlias, srcAlias, typeName, isPtr
}

func (r *depResolver) pickTopLevelName(node *DepNode, paramName string) string {
	base := ""
	if queue := r.fieldNamesMap[node.TypeKey]; len(queue) > 0 {
		base = queue[0]
		r.fieldNamesMap[node.TypeKey] = queue[1:]
	} else if paramName != "" && paramName != "_" {
		base = paramName
	} else {
		base = lowerCamel(node.TypeName)
	}
	return r.uniqueVarName(base)
}

func (r *depResolver) assignNestedNames(top []*DepNode) {
	visited := map[*DepNode]bool{}
	var walk func(n *DepNode)
	walk = func(n *DepNode) {
		if n == nil || visited[n] {
			return
		}
		visited[n] = true
		if n.VarName == "" {
			base := lowerCamel(n.TypeName)
			if n.Kind == KindMock {
				base = "mock" + n.Mock.InterfaceName
			} else if n.Kind == KindMissingMock {
				base = "mock" + n.TypeName
			}
			n.VarName = r.uniqueVarName(base)
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	for _, n := range top {
		walk(n)
	}
}

func (r *depResolver) uniqueVarName(base string) string {
	if base == "" {
		base = "dep"
	}
	if !r.usedVarNames[base] {
		r.usedVarNames[base] = true
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		if !r.usedVarNames[cand] {
			r.usedVarNames[cand] = true
			return cand
		}
	}
}

func expandParams(fl *ast.FieldList) []paramSpec {
	if fl == nil {
		return nil
	}
	var out []paramSpec
	for _, field := range fl.List {
		if _, isEllipsis := field.Type.(*ast.Ellipsis); isEllipsis {
			continue
		}
		if len(field.Names) == 0 {
			out = append(out, paramSpec{expr: field.Type})
			continue
		}
		for _, ident := range field.Names {
			out = append(out, paramSpec{name: ident.Name, expr: field.Type})
		}
	}
	return out
}

func findPackageConstructor(pkg *PackageInfo, typeName string) *ast.FuncDecl {
	var candidates []*ast.FuncDecl
	for _, fn := range pkg.Funcs {
		if fn == nil || fn.Recv != nil || !token.IsExported(fn.Name.Name) {
			continue
		}
		if fn.Type == nil || fn.Type.Results == nil || len(fn.Type.Results.List) == 0 {
			continue
		}
		if matchesSamePkgResult(fn.Type.Results.List[0].Type, typeName) {
			candidates = append(candidates, fn)
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.Slice(candidates, func(i, j int) bool {
		pi := ctorPriority(candidates[i].Name.Name)
		pj := ctorPriority(candidates[j].Name.Name)
		if pi != pj {
			return pi < pj
		}
		return candidates[i].Name.Name < candidates[j].Name.Name
	})
	return candidates[0]
}

func matchesSamePkgResult(expr ast.Expr, typeName string) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == typeName
}

func ctorPriority(name string) int {
	if strings.HasPrefix(name, "New") || strings.HasPrefix(name, "Initialize") || strings.HasPrefix(name, "Init") {
		return 0
	}
	return 1
}

func lowerCamel(s string) string {
	var words []string
	var cur []rune
	for _, r := range s {
		if r == '_' || r == '-' || r == '.' || unicode.IsSpace(r) {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = nil
			}
			continue
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	if len(words) == 0 {
		return s
	}

	var b strings.Builder
	for i, w := range words {
		if i == 0 {
			b.WriteString(lowercaseLeadingWord(w))
		} else {
			r, size := utf8.DecodeRuneInString(w)
			b.WriteRune(unicode.ToUpper(r))
			b.WriteString(w[size:])
		}
	}
	return b.String()
}

func lowercaseLeadingWord(w string) string {
	runes := []rune(w)
	if len(runes) == 0 {
		return ""
	}
	allUpper := true
	for _, r := range runes {
		if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
			allUpper = false
			break
		}
	}
	if allUpper {
		return strings.ToLower(w)
	}
	i := 0
	for i < len(runes) && unicode.IsUpper(runes[i]) {
		i++
	}
	if i == 0 {
		return w
	}
	if i == 1 {
		runes[0] = unicode.ToLower(runes[0])
		return string(runes)
	}
	for j := 0; j < i-1; j++ {
		runes[j] = unicode.ToLower(runes[j])
	}
	return string(runes)
}
