package helper

import (
	"bytes"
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

func TestGenerateMockVars_GroupedByMethod(t *testing.T) {
	vars := []models.ModelVar{
		{VarName: "mockRespB", PkgName: "model", TypeName: "RespB", ModelKey: "model.RespB", MethodName: "CreateOrder"},
		{VarName: "mockReqA", PkgName: "model", TypeName: "ReqA", ModelKey: "model.ReqA", MethodName: "CreateOrder"},
		{VarName: "mockGetReq", PkgName: "model", TypeName: "GetReq", ModelKey: "model.GetReq", MethodName: "GetOrder"},
	}

	f := jen.NewFile("tests")
	f.Var().Defs(GenerateMockVars(vars)...)
	var buf bytes.Buffer
	require.NoError(t, f.Render(&buf))
	out := buf.String()

	assert.Contains(t, out, "// CreateOrder\n\tmockReqA  model.ReqA\n\tmockRespB model.RespB\n\n\t// GetOrder\n\tmockGetReq model.GetReq")
}
