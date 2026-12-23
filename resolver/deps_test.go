package resolver

import (
	"bytes"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadAggregateUsecaseBundle(t *testing.T) *models.UsecaseBundle {
	t.Helper()
	ucPath := filepath.Join("..", "examples", "aggregate", "usecase", "usecase.go")
	fset := token.NewFileSet()
	fileNode, err := goparser.ParseFile(fset, ucPath, nil, goparser.AllErrors)
	require.NoError(t, err)

	bundle := &models.UsecaseBundle{
		StructName:    "usecaseTestMocks",
		InterfaceName: "Usecase",
		MergedImports: parser.ParseImportAST(ucPath),
	}
	for _, decl := range fileNode.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}

			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != "usecase" {
					continue
				}

				if st, ok := ts.Type.(*ast.StructType); ok {
					bundle.StructType = st
				}
			}
		case *ast.FuncDecl:
			if d.Name.Name == "InitializeV1Usecase" {
				bundle.FuncConsDecl = d
			}
		}
	}

	require.NotNil(t, bundle.StructType)
	require.NotNil(t, bundle.FuncConsDecl)
	return bundle
}

func TestResolveTopLevel_PrefersMocksOverLeafConstructors(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.UsecaseImportPath = cfg.MainPkg + "/examples/aggregate/usecase"
	cfg.UsecasePkg = "usecase"
	cfg.TestHelperPath = cfg.MainPkg + "/tests/helper"
	cfg.MockInputs = []string{"examples/aggregate/testmocks"}

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	bundle := loadAggregateUsecaseBundle(t)
	r := newDepResolver(cfg, bundle, idx)
	top := r.resolveTopLevel(bundle)

	require.Len(t, top, 4)

	assert.Equal(t, KindAggregate, top[0].Kind)
	assert.Equal(t, "InitializeRepository", top[0].CtorName)
	require.Len(t, top[0].Children, 3)
	assert.Equal(t, KindMock, top[0].Children[0].Kind)
	assert.Equal(t, "MockPostgreRepository", top[0].Children[0].Mock.TypeName)
	assert.Equal(t, KindMock, top[0].Children[1].Kind)
	assert.Equal(t, "MockRedisRepository", top[0].Children[1].Mock.TypeName)
	assert.Equal(t, KindProvider, top[0].Children[2].Kind)

	assert.Equal(t, KindProvider, top[1].Kind)
	assert.Same(t, top[1], top[0].Children[2])

	assert.Equal(t, KindAggregate, top[2].Kind)
	assert.Equal(t, "InitializeHost", top[2].CtorName)
	require.Len(t, top[2].Children, 2)
	assert.Equal(t, KindMock, top[2].Children[0].Kind)
	assert.Equal(t, "MockHostMarsInterface", top[2].Children[0].Mock.TypeName)
	assert.Same(t, top[1], top[2].Children[1])

	assert.Equal(t, KindValue, top[3].Kind)
}

func TestResolveTopLevel_ManualContainerMockOverridesExpansion(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.UsecaseImportPath = cfg.MainPkg + "/examples/aggregate/usecase"
	cfg.UsecasePkg = "usecase"
	cfg.TestHelperPath = cfg.MainPkg + "/tests/helper"
	cfg.MockInputs = []string{
		"examples/aggregate/repositories/mocks",
		"examples/aggregate/testmocks",
	}

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	bundle := loadAggregateUsecaseBundle(t)
	r := newDepResolver(cfg, bundle, idx)
	top := r.resolveTopLevel(bundle)

	require.Len(t, top, 4)
	assert.Equal(t, KindMock, top[0].Kind)
	assert.Equal(t, "MockRepository", top[0].Mock.TypeName)
}

func TestResolveTopLevel_FallbackToConstructorWhenNoMock(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.UsecaseImportPath = cfg.MainPkg + "/examples/aggregate/usecase"
	cfg.UsecasePkg = "usecase"
	cfg.TestHelperPath = cfg.MainPkg + "/tests/helper"
	cfg.ScanMocks = false

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	bundle := loadAggregateUsecaseBundle(t)
	r := newDepResolver(cfg, bundle, idx)
	top := r.resolveTopLevel(bundle)

	require.Len(t, top, 4)
	assert.Equal(t, KindAggregate, top[0].Kind)
	assert.Equal(t, "InitializeRepository", top[0].CtorName)
	require.Len(t, top[0].Children, 3)
	assert.Equal(t, KindAggregate, top[0].Children[0].Kind)
	assert.Equal(t, "InitializePostgreRepository", top[0].Children[0].CtorName)
}

func TestBuildRepoMetadata_MocksOnlyStructAndNoGlobalVars(t *testing.T) {
	cfg := baseTestConfig(t)
	cfg.UsecaseImportPath = cfg.MainPkg + "/examples/aggregate/usecase"
	cfg.UsecasePkg = "usecase"
	cfg.TestHelperPath = cfg.MainPkg + "/tests/helper"
	cfg.MockInputs = []string{"examples/aggregate/testmocks"}

	idx, err := BuildMockIndex(cfg)
	require.NoError(t, err)

	bundle := loadAggregateUsecaseBundle(t)
	f := jen.NewFile("tests")
	repo := BuildRepoMetadata(bundle, cfg, f, idx)

	assert.Len(t, repo.StructFields, 3)
	assert.Len(t, repo.FuncReturn, 3)
	assert.Len(t, repo.UsecaseParams, 4)

	assert.Equal(t, "r.postgreRepository", repo.MockBindings["Repo.GetPostgre"].VarExpr)
	assert.True(t, repo.MockBindings["Repo.GetPostgre"].IsField)
	assert.Equal(t, "r.redisRepository", repo.MockBindings["Repo.GetRedis"].VarExpr)
	assert.True(t, repo.MockBindings["Repo.GetRedis"].IsField)
	assert.Equal(t, "r.hostMarsInterface", repo.MockBindings["Host.Mars"].VarExpr)
	assert.True(t, repo.MockBindings["Host.Mars"].IsField)

	f.Type().Id(bundle.StructName).Struct(repo.StructFields...).Line()
	f.Func().Id("newV1UsecaseTestSetup").
		Params(jen.Id("t").Op("*").Qual("testing", "T")).
		Params(
			jen.Qual(cfg.UsecaseImportPath, bundle.InterfaceName),
			jen.Op("*").Id(bundle.StructName),
		).
		Block(
			jen.Id("t").Dot("Helper").Params().Line(),
			jen.Add(repo.ModelsPtr...),
			jen.Return(
				jen.Qual(cfg.UsecaseImportPath, bundle.FuncConsDecl.Name.Name).Params(repo.UsecaseParams...),
				jen.Op("&").Id(bundle.StructName).Values(repo.FuncReturn),
			),
		).Line()

	var buf bytes.Buffer
	require.NoError(t, f.Render(&buf))
	out := buf.String()
	_, err = goparser.ParseFile(token.NewFileSet(), "main_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)

	assert.Contains(t, out, "type usecaseTestMocks struct {\n\tpostgreRepository *postgreMock.MockPostgreRepository\n\tredisRepository   *redisMock.MockRedisRepository\n\thostMarsInterface *testmocks.MockHostMarsInterface\n}")
	assert.Contains(t, out, "postgreRepository := postgreMock.NewMockPostgreRepository(t)")
	assert.Contains(t, out, "redisRepository := redisMock.NewMockRedisRepository(t)")
	assert.Contains(t, out, "hostMarsInterface := testmocks.NewMockHostMarsInterface(t)")
	assert.Contains(t, out, "return usecase.InitializeV1Usecase(")
	assert.NotContains(t, out, "var (")
}
