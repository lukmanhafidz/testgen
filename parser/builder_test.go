package parser

import (
	"bytes"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatSuccessTestName(t *testing.T) {
	assert.Equal(t, "Success Get Invoices", helper.FormatSuccessTestName("GetInvoicesUsecase"))
	assert.Equal(t, "Success Health Check", helper.FormatSuccessTestName("HealthCheck"))
	assert.Equal(t, "Success List Approval", helper.FormatSuccessTestName("ListApprovalUseCase"))
	assert.Equal(t, "Success", helper.FormatSuccessTestName("Usecase"))
}

func TestBuildMethodTestFiles_RunTestAndOneLineCall(t *testing.T) {
	bundle := &models.UsecaseBundle{
		FilePaths:     []string{"usecases/v1/v1.usecase.go", "usecases/v1/v1.usecase.get-invoices.go"},
		StructName:    "usecaseTestMocks",
		InterfaceName: "Usecase",
		MethodToFile: map[string]string{
			"GetInvoicesUsecase": "usecases/v1/v1.usecase.get-invoices.go",
		},
		InterfaceType: &ast.InterfaceType{
			Methods: &ast.FieldList{
				List: []*ast.Field{
					{
						Names: []*ast.Ident{{Name: "GetInvoicesUsecase"}},
						Type:  &ast.FuncType{},
					},
				},
			},
		},
		ModelVars: []models.ModelVar{
			{VarName: "invoice", PkgName: "model", TypeName: "Invoice", ModelKey: "model.Invoice", MethodName: "GetInvoicesUsecase"},
		},
	}
	cfg := models.GenConfig{
		UsecasePkg:        "usecases",
		UsecaseImportPath: "indomarco-df-transaction-sch/usecases/v1",
	}

	fileOrder, testFiles, funcsByOut, resultsFunc, emittedFixtures := BuildMethodTestFiles(bundle, cfg, &models.RepoMetadata{}, nil)

	require.Equal(t, []string{"v1.usecase.get-invoices_test.go"}, fileOrder)
	assert.True(t, emittedFixtures["GetInvoicesUsecase"])

	mainFile := jen.NewFile("tests")
	mainFile.Func().Id("TestV1Usecase").Params(jen.Id("t").Op("*").Qual("testing", "T")).Block(resultsFunc...)
	var mainBuf bytes.Buffer
	require.NoError(t, mainFile.Render(&mainBuf))
	mainOut := mainBuf.String()

	assert.Contains(t, mainOut, "m.TestGetInvoicesUsecase(t, uc)")
	assert.NotContains(t, mainOut, "assert.Equal")
	assert.NotContains(t, mainOut, "Result :=")

	methodFile := testFiles["v1.usecase.get-invoices_test.go"]
	methodFile.ImportName(cfg.UsecaseImportPath, cfg.UsecasePkg)
	for _, fn := range funcsByOut["v1.usecase.get-invoices_test.go"] {
		methodFile.Add(fn)
	}

	var methodBuf bytes.Buffer
	require.NoError(t, methodFile.Render(&methodBuf))
	methodOut := methodBuf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "v1.usecase.get-invoices_test.go", methodOut, goparser.AllErrors)
	require.NoError(t, err, methodOut)

	assert.Contains(t, methodOut, "type getInvoicesUsecaseFixture struct {")
	assert.Contains(t, methodOut, "func newGetInvoicesUsecaseFixture() getInvoicesUsecaseFixture {")
	assert.Contains(t, methodOut, "// TestGetInvoicesUsecase tests Usecase.GetInvoicesUsecase.")
	assert.Contains(t, methodOut, "func (r *usecaseTestMocks) TestGetInvoicesUsecase(t *testing.T, usecase usecases.Usecase) {")
	assert.NotContains(t, methodOut, ") bool {")
	assert.NotContains(t, methodOut, "initializeV1UsecaseData")
	assert.Contains(t, methodOut, `RunTest(t, "Success Get Invoices", func(t *testing.T) {`)
	assert.NotContains(t, methodOut, "}\nfunc ")
	assert.NotContains(t, methodOut, "}\n//")
}

func TestBuildUsecaseTestFile_RendersSetupWithoutGlobals(t *testing.T) {
	cfg := models.GenConfig{
		UsecasePkg:        "order",
		UsecaseImportPath: "example.com/app/internal/order",
		TestHelperPath:    "example.com/app/tests/helper",
		ConstantsPath:     "example.com/app/constants",
	}
	bundle := &models.UsecaseBundle{
		StructName:    "orderTestMocks",
		InterfaceName: "IOrderUsecase",
		ConstructName: "newOrderUsecaseTestSetup",
		FuncConsDecl: &ast.FuncDecl{
			Name: ast.NewIdent("NewOrderUsecase"),
		},
	}
	repo := &models.RepoMetadata{
		HasGormDB: true,
		StructFields: []jen.Code{
			jen.Id("orderRepo").Op("*").Qual("example.com/app/mocks", "IOrderRepo"),
		},
		ModelsPtr: []jen.Code{
			jen.List(jen.Id("db"), jen.Id("_")).Op(":=").Qual(cfg.TestHelperPath, "MockDBConn").Params(jen.Nil(), jen.False(), jen.False()).Line(),
			jen.Id("orderRepo").Op(":=").Qual("example.com/app/mocks", "NewIOrderRepo").Params(jen.Id("t")).Line(),
		},
		FuncReturn: jen.Dict{
			jen.Id("orderRepo"): jen.Id("orderRepo"),
		},
		UsecaseParams: []jen.Code{
			jen.Id("db"),
			jen.Id("orderRepo"),
		},
	}
	resultsFunc := []jen.Code{
		jen.Id("m").Dot("TestCreateOrder").Params(jen.Id("t"), jen.Id("uc")).Line(),
	}

	f := jen.NewFile("tests")
	f.ImportName(cfg.UsecaseImportPath, cfg.UsecasePkg)
	f.ImportName(cfg.TestHelperPath, "testhelper")
	f.ImportName("example.com/app/mocks", "mocks")
	BuildUsecaseTestFile(cfg, bundle, repo, resultsFunc, f)

	var buf bytes.Buffer
	require.NoError(t, f.Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "main_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)

	assert.NotContains(t, out, "var (")
	assert.Contains(t, out, "type orderTestMocks struct {")
	assert.Contains(t, out, "func newOrderUsecaseTestSetup(t *testing.T) (order.IOrderUsecase, *orderTestMocks) {")
	assert.Contains(t, out, "t.Helper()")
	assert.Contains(t, out, "constants.MODE = constants.MODE_UNIT_TEST")
	assert.Contains(t, out, "db, _ := testhelper.MockDBConn(nil, false, false)")
	assert.Contains(t, out, "orderRepo := mocks.NewIOrderRepo(t)")
	assert.Contains(t, out, "return order.NewOrderUsecase(db, orderRepo), &orderTestMocks{orderRepo: orderRepo}")
	assert.Contains(t, out, "uc, m := newOrderUsecaseTestSetup(t)")
	assert.Contains(t, out, "m.TestCreateOrder(t, uc)")
}
