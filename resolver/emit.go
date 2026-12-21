package resolver

import (
	"fmt"
	"go/ast"
	"path"
	"path/filepath"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
)

type depEmitter struct {
	cfg         models.GenConfig
	bundle      *models.UsecaseBundle
	file        *jen.File
	repo        *models.RepoMetadata
	emitted     map[*DepNode]bool
	aliasByPath map[string]string
	usedAliases map[string]bool
}

// BuildRepoMetadata resolves constructor dependencies recursively and emits RepoMetadata for usecase_test.go.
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
		repo:        &models.RepoMetadata{FuncReturn: jen.Dict{}},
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
		if node.IsGormDB {
			em.repo.UsecaseParams = append(em.repo.UsecaseParams, jen.Id(node.VarName))
			continue
		}
		em.repo.UsecaseParams = append(em.repo.UsecaseParams, jen.Id(bundle.StructName+"Test").Dot(node.VarName))
	}

	return em.repo
}

func (em *depEmitter) emitNode(node *DepNode) {
	if node == nil || em.emitted[node] {
		return
	}
	em.emitted[node] = true

	for _, child := range node.Children {
		em.emitNode(child)
	}

	if node.IsTopLevel && node.IsGormDB {
		em.repo.HasGormDB = true
		em.repo.DbVarName = node.VarName
		return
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
	mockQual := jen.Qual(node.Mock.ImportPath, node.Mock.TypeName)
	fieldType := jen.Op("*").Add(mockQual)

	var initStmt jen.Code
	if node.Mock.CtorName != "" {
		em.repo.NeedsT = true
		initStmt = jen.Id(node.VarName).Op(":=").Qual(node.Mock.ImportPath, node.Mock.CtorName).Params(jen.Id("t")).Line()
	} else {
		initStmt = jen.Id(node.VarName).Op(":=").Id("new").Params(mockQual).Line()
	}

	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)
}

func (em *depEmitter) emitAggregate(node *DepNode) {
	fieldType := em.nodeTypeCode(node)
	em.registerNonMockImport(node.CtorImportPath, "")

	args := make([]jen.Code, 0, len(node.Children))
	for _, child := range node.Children {
		args = append(args, jen.Id(child.VarName))
	}

	initStmt := jen.Id(node.VarName).Op(":=").Qual(node.CtorImportPath, node.CtorName).Params(args...).Line()
	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)
}

func (em *depEmitter) emitProvider(node *DepNode) {
	spec, _ := LookupProvider(node.TypeKey)
	fieldType := em.nodeTypeCode(node)

	var initStmt jen.Code
	if node.IsGormDB {
		initStmt = jen.List(jen.Id(node.VarName), jen.Id("_")).Op(":=").Add(spec.Expr(em.cfg, em.file)).Line()
	} else {
		initStmt = jen.Id(node.VarName).Op(":=").Add(spec.Expr(em.cfg, em.file)).Line()
	}

	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, initStmt)
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)
}

func (em *depEmitter) emitMissingMock(node *DepNode) {
	fieldType := em.nodeTypeCode(node)
	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.ModelsPtr = append(em.repo.ModelsPtr,
		jen.Comment(fmt.Sprintf("TODO: no mock found for %s; pass it with -mocks", node.TypeKey)).Line(),
		jen.Var().Id(node.VarName).Add(fieldType).Line(),
	)
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)
}

func (em *depEmitter) emitValue(node *DepNode) {
	fieldType := em.nodeTypeCode(node)
	em.repo.StructFields = append(em.repo.StructFields, jen.Id(node.VarName).Add(fieldType))
	em.repo.ModelsPtr = append(em.repo.ModelsPtr, jen.Var().Id(node.VarName).Add(fieldType).Line())
	em.repo.FuncReturn[jen.Id(node.VarName)] = jen.Id(node.VarName)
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
	if em.cfg.MainPkg != "" && strings.HasPrefix(impPath, em.cfg.MainPkg+"/") {
		rel := strings.TrimPrefix(impPath, em.cfg.MainPkg+"/")
		if name := parser.ParseDirPackageName(filepath.Join(em.cfg.CurrentDir, filepath.FromSlash(rel))); name != "" {
			return name
		}
	}
	return path.Base(impPath)
}
