package resolver

import (
	"fmt"
	"go/ast"
	"path"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
)

type depEmitter struct {
	cfg         models.GenConfig
	bundle      *models.UsecaseBundle
	file        *jen.File
	repo        *models.RepoMetadata
	resolver    *depResolver
	emitted     map[*DepNode]bool
	aliasByPath map[string]string
	usedAliases map[string]bool
}

// BuildRepoMetadata resolves constructor dependencies recursively and emits RepoMetadata for main_test.go.
func BuildRepoMetadata(
	bundle *models.UsecaseBundle,
	cfg models.GenConfig,
	file *jen.File,
	idx *MockIndex,
) *models.RepoMetadata {
	r := newDepResolver(cfg, bundle, idx)
	top := r.resolveTopLevel(bundle)

	em := &depEmitter{
		cfg:         cfg,
		bundle:      bundle,
		file:        file,
		repo:        &models.RepoMetadata{FuncReturn: jen.Dict{}, MockBindings: map[string]models.MockBinding{}},
		resolver:    r,
		emitted:     map[*DepNode]bool{},
		aliasByPath: map[string]string{},
		usedAliases: map[string]bool{
			"testing":    true,
			"assert":     true,
			"testhelper": true,
		},
	}
	em.aliasByPath[cfg.TestHelperPath] = "testhelper"
	em.reserveImportAlias(cfg.UsecaseImportPath, cfg.UsecasePkg, false)

	for _, node := range top {
		em.emitNode(node)
	}

	for _, node := range top {
		em.repo.UsecaseParams = append(em.repo.UsecaseParams, jen.Id(node.VarName))
	}

	em.buildMockBindings(top)
	return em.repo
}

func (em *depEmitter) buildMockBindings(top []*DepNode) {
	for _, node := range top {
		if node == nil || node.IsGormDB {
			continue
		}

		switch node.Kind {
		case KindMock:
			em.repo.MockBindings[node.VarName] = models.MockBinding{
				VarExpr: "r." + node.VarName,
				IsField: true,
				Methods: node.Mock.Methods,
			}
		case KindAggregate:
			em.bindAggregateChildren(node)
		}
	}
}

func (em *depEmitter) bindAggregateChildren(node *DepNode) {
	if node.PkgInfo == nil {
		return
	}

	childMocks := map[string]*DepNode{}
	for _, child := range node.Children {
		if child != nil && child.Kind == KindMock {
			childMocks[child.TypeKey] = child
		}
	}

	if len(childMocks) == 0 {
		return
	}

	ts, ok := node.PkgInfo.Types[node.TypeName]
	if !ok {
		return
	}

	tsImports := node.PkgInfo.TypeImports[node.TypeName]

	switch t := ts.Type.(type) {
	case *ast.InterfaceType:
		if t.Methods == nil {
			return
		}

		for _, m := range t.Methods.List {
			if len(m.Names) == 0 {
				continue
			}

			fnType, ok := m.Type.(*ast.FuncType)
			if !ok || countFieldList(fnType.Params) != 0 || countFieldList(fnType.Results) != 1 {
				continue
			}

			retKey, _, _, _, _, _ := em.resolver.describeType(fnType.Results.List[0].Type, tsImports, node.PkgInfo.ImportPath)
			if child, found := childMocks[retKey]; found {
				em.repo.MockBindings[node.VarName+"."+m.Names[0].Name] = models.MockBinding{
					VarExpr: "r." + child.VarName,
					IsField: true,
					Methods: child.Mock.Methods,
				}
			}
		}
	case *ast.StructType:
		if t.Fields == nil {
			return
		}

		for _, f := range t.Fields.List {
			fieldKey, _, _, _, _, _ := em.resolver.describeType(f.Type, tsImports, node.PkgInfo.ImportPath)
			child, found := childMocks[fieldKey]
			if !found {
				continue
			}

			for _, ident := range f.Names {
				if ident.IsExported() {
					em.repo.MockBindings[node.VarName+"."+ident.Name] = models.MockBinding{
						VarExpr: "r." + child.VarName,
						IsField: true,
						Methods: child.Mock.Methods,
					}
				}
			}
		}
	}
}

func (em *depEmitter) emitNode(node *DepNode) {
	if node == nil || em.emitted[node] {
		return
	}

	em.emitted[node] = true

	for _, child := range node.Children {
		em.emitNode(child)
	}

	switch node.Kind {
	case KindMock:
		em.emitMock(node)
	case KindAggregate:
		em.emitAggregate(node)
	case KindProvider:
		em.emitProvider(node)
	case KindMissingMock:
		em.emitMissingMock(node)
	default:
		em.emitValue(node)
	}
}

func (em *depEmitter) emitMock(node *DepNode) {
	em.registerMockImport(node.Mock)
	fieldType := jen.Op("*").Qual(node.Mock.ImportPath, node.Mock.TypeName)

	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)

	var initStmt jen.Code
	if node.Mock.CtorName != "" {
		initStmt = jen.Id(node.VarName).Op(":=").Qual(node.Mock.ImportPath, node.Mock.CtorName).Params(jen.Id("t")).Line()
	} else {
		initStmt = jen.Id(node.VarName).Op(":=").Id("new").Params(jen.Qual(node.Mock.ImportPath, node.Mock.TypeName)).Line()
	}

	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
}

func (em *depEmitter) emitAggregate(node *DepNode) {
	em.registerNonMockImport(node.CtorImportPath, "")

	args := make([]jen.Code, 0, len(node.Children))
	for _, child := range node.Children {
		args = append(args, jen.Id(child.VarName))
	}

	initStmt := jen.Id(node.VarName).Op(":=").Qual(node.CtorImportPath, node.CtorName).Params(args...).Line()
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
}

func (em *depEmitter) emitProvider(node *DepNode) {
	spec, _ := LookupProvider(node.TypeKey)

	var initStmt jen.Code
	if node.IsGormDB {
		em.repo.HasGormDB = true
		initStmt = jen.List(jen.Id(node.VarName), jen.Id("_")).Op(":=").Add(spec.Expr(em.cfg, em.file)).Line()
	} else {
		initStmt = jen.Id(node.VarName).Op(":=").Add(spec.Expr(em.cfg, em.file)).Line()
	}

	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
}

func (em *depEmitter) emitMissingMock(node *DepNode) {
	fieldType := em.nodeTypeCode(node)
	em.repo.ModelsPtr = append(em.repo.ModelsPtr,
		jen.Comment(fmt.Sprintf("TODO: no mock found for %s; pass it with -mocks", node.TypeKey)).Line(),
		jen.Var().Id(node.VarName).Add(fieldType).Line(),
	)
}

func (em *depEmitter) emitValue(node *DepNode) {
	fieldType := em.nodeTypeCode(node)
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, jen.Var().Id(node.VarName).Add(fieldType).Line())
}

func (em *depEmitter) nodeTypeCode(node *DepNode) jen.Code {
	if node.ImportPath != "" && node.TypeName != "" {
		em.registerNonMockImport(node.ImportPath, node.SourceAlias)
		base := jen.Qual(node.ImportPath, node.TypeName)
		if node.IsPtr {
			return jen.Op("*").Add(base)
		}

		return base
	}

	return em.exprFallbackCode(node.RawExpr)
}

func (em *depEmitter) exprFallbackCode(expr ast.Expr) jen.Code {
	switch t := expr.(type) {
	case *ast.Ident:
		return jen.Id(t.Name)
	case *ast.StarExpr:
		return jen.Op("*").Add(em.exprFallbackCode(t.X))
	case *ast.ArrayType:
		return jen.Index().Add(em.exprFallbackCode(t.Elt))
	case *ast.MapType:
		return jen.Map(em.exprFallbackCode(t.Key)).Add(em.exprFallbackCode(t.Value))
	case *ast.InterfaceType:
		return jen.Interface()
	default:
		return jen.Any()
	}
}

func (em *depEmitter) registerMockImport(entry MockEntry) {
	if _, ok := em.aliasByPath[entry.ImportPath]; ok {
		return
	}

	desired := mockPackageAlias(entry, em.cfg.MainPkg)
	em.reserveImportAlias(entry.ImportPath, desired, true)
}

func (em *depEmitter) registerNonMockImport(impPath, sourceAlias string) {
	if impPath == "" {
		return
	}

	if _, ok := em.aliasByPath[impPath]; ok {
		return
	}

	if sourceAlias != "" {
		em.reserveImportAlias(impPath, sourceAlias, true)
		return
	}

	pkgName := em.pkgNameForImport(impPath)
	em.reserveImportAlias(impPath, pkgName, false)
}

func (em *depEmitter) reserveImportAlias(impPath, desired string, forceAlias bool) {
	if desired == "" {
		desired = path.Base(impPath)
	}

	alias := desired
	isLocalAlias := forceAlias
	if em.usedAliases[alias] {
		isLocalAlias = true
		for i := 2; ; i++ {
			cand := fmt.Sprintf("%s%d", desired, i)
			if !em.usedAliases[cand] {
				alias = cand
				break
			}
		}
	}

	em.aliasByPath[impPath] = alias
	em.usedAliases[alias] = true

	if isLocalAlias {
		em.file.ImportAlias(impPath, alias)
	} else {
		em.file.ImportName(impPath, alias)
	}
}

func (em *depEmitter) pkgNameForImport(impPath string) string {
	if dir, ok := helper.LocalDirForImport(em.cfg.CurrentDir, em.cfg.MainPkg, impPath); ok {
		if name := parser.ParseDirPackageName(dir); name != "" {
			return name
		}
	}

	return path.Base(impPath)
}
