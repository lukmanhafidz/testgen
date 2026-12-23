package helper

import (
	"bytes"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListNonTestGoFiles(t *testing.T) {
	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	require.NoError(t, os.MkdirAll(subDir, 0755))

	for _, rel := range []string{
		"usecase.go",
		"order.go",
		"order_test.go",
		"readme.txt",
		filepath.Join("sub", "inner.go"),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte("package p\n"), 0644))
	}

	got, err := ListNonTestGoFiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{
		filepath.Join(dir, "order.go"),
		filepath.Join(dir, "usecase.go"),
	}, got)
}

func TestAssignFixtureFieldNames_DeduplicationAndKeywords(t *testing.T) {
	vars := []models.ModelVar{
		{PkgName: "postgre", TypeName: "Invoice", ModelKey: "postgre.Invoice", MethodName: "CreateOrder"},
		{PkgName: "dto", TypeName: "Invoice", ModelKey: "dto.Invoice", MethodName: "CreateOrder"},
		{PkgName: "model", TypeName: "Type", ModelKey: "model.Type", MethodName: "CreateOrder"},
		{PkgName: "postgre", TypeName: "Invoice", ModelKey: "postgre.Invoice", MethodName: "GetOrder"},
	}

	AssignFixtureFieldNames(vars)

	assert.Equal(t, "postgreInvoice", vars[0].VarName)
	assert.Equal(t, "invoice", vars[1].VarName)
	assert.Equal(t, "modelType", vars[2].VarName)
	assert.Equal(t, "invoice", vars[3].VarName)
}

func TestBuildFixtureDecls(t *testing.T) {
	vars := []models.ModelVar{
		{VarName: "resp", PkgName: "model", TypeName: "Resp", ModelKey: "model.Resp", ImportPath: "example.com/app/model", MethodName: "CreateOrder"},
		{VarName: "req", PkgName: "model", TypeName: "Req", ModelKey: "model.Req", ImportPath: "example.com/app/model", MethodName: "CreateOrder"},
		{VarName: "other", PkgName: "model", TypeName: "Other", ModelKey: "model.Other", ImportPath: "example.com/app/model", MethodName: "GetOrder"},
	}

	f := jen.NewFile("tests")
	decls := BuildFixtureDecls("CreateOrder", vars, f)
	require.Len(t, decls, 2)
	for _, d := range decls {
		f.Add(d)
	}

	var buf bytes.Buffer
	require.NoError(t, f.Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "order_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)

	assert.Contains(t, out, "// createOrderFixture holds test data for CreateOrder.")
	assert.Contains(t, out, "type createOrderFixture struct {")
	assert.Contains(t, out, "req  model.Req")
	assert.Contains(t, out, "resp model.Resp")
	assert.Contains(t, out, "// newCreateOrderFixture returns default test data for CreateOrder.")
	assert.Contains(t, out, "func newCreateOrderFixture() createOrderFixture {")
	assert.Contains(t, out, "req:  model.Req{}")
	assert.Contains(t, out, "resp: model.Resp{}")
	assert.NotContains(t, out, "other")
	assert.Contains(t, out, "}\n\n// newCreateOrderFixture")
}

func TestNormalizeTestMocksNameAndSetupFuncName(t *testing.T) {
	assert.Equal(t, "orderTestMocks", NormalizeTestMocksName("orderUsecase"))
	assert.Equal(t, "orderTestMocks", NormalizeTestMocksName("OrderUsecase"))
	assert.Equal(t, "usecaseTestMocks", NormalizeTestMocksName("usecase"))
	assert.Equal(t, "approvalTestMocks", NormalizeTestMocksName("approvalUseCase"))
	assert.Equal(t, "orderTestMocks", NormalizeTestMocksName("orderTestMocks"))

	assert.Equal(t, "newOrderUsecaseTestSetup", BuildTestSetupFuncName("NewOrderUsecase"))
	assert.Equal(t, "newV1UsecaseTestSetup", BuildTestSetupFuncName("InitializeV1Usecase"))
	assert.Equal(t, "newApprovalUsecaseTestSetup", BuildTestSetupFuncName("InitApprovalUsecase"))
	assert.Equal(t, "newCreateUsecaseTestSetup", BuildTestSetupFuncName("CreateUsecase"))
}
