package bodygen

import (
	"bytes"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func renderBody(t *testing.T, stmts []jen.Code, f *jen.File) string {
	t.Helper()
	f.Func().Id("testFunc").Params(jen.Id("t").Op("*").Qual("testing", "T")).Block(stmts...)
	var buf bytes.Buffer
	require.NoError(t, f.Render(&buf))
	return buf.String()
}

func parseSnippetFunc(t *testing.T, src, funcName string) (*ast.FuncDecl, *ast.StructType, map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, "snippet.go", src, goparser.AllErrors)
	require.NoError(t, err)

	var fn *ast.FuncDecl
	var st *ast.StructType
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == funcName {
				fn = d
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if s, ok := ts.Type.(*ast.StructType); ok {
					st = s
				}
			}
		}
	}
	require.NotNil(t, fn)
	require.NotNil(t, st)
	return fn, st, parser.ExtractImportsFromAST(file)
}

func TestBuildMethodBody_AggregateTransactionOutParamAndTodo(t *testing.T) {
	src := `package usecases
import (
	"context"
	"example.com/app/models/adapterdf"
	"example.com/app/models/postgre"
	"gorm.io/gorm"
)
type usecase struct {
	Repo any
	Host any
	Logs any
}
func (u *usecase) DoTheJobInquiry(ctx context.Context, req *postgre.PaymentDf) error {
	var inv postgre.InvoicesDf
	if err := u.Repo.GetPostgre().FindOneFirstInvoiceDf(ctx, &inv); err != nil {
		return err
	}
	_, err := u.Host.GetAdapterDF().CheckStatus(ctx, adapterdf.CheckStatusRequest{})
	if err != nil {
		return err
	}
	var audit postgre.PaymentDfAuditLog
	if err := u.Repo.GetPostgre().CreatePaymentDfAuditLog(ctx, &audit); err != nil {
		return err
	}
	_ = u.Repo.GetPostgre().Transaction(func(tx *gorm.DB) error {
		return u.Repo.GetPostgre().UpdateInvoiceDfTx(ctx, &inv, tx)
	})
	return u.TransactionSuccessAndSetPaymentToMars(ctx)
}
`
	fn, st, imports := parseSnippetFunc(t, src, "DoTheJobInquiry")
	bundle := &models.UsecaseBundle{
		StructType:        st,
		MethodDecls:       map[string]*ast.FuncDecl{"DoTheJobInquiry": fn},
		MethodToFile:      map[string]string{"DoTheJobInquiry": "inquiry.go"},
		FileImportsByPath: map[string]map[string]string{"inquiry.go": imports},
		MergedImports:     imports,
		ModelVars: []models.ModelVar{
			{VarName: "mockInvoicesDfDoThe", PkgName: "postgre", TypeName: "InvoicesDf", ImportPath: "example.com/app/models/postgre", MethodName: "DoTheJobInquiry"},
			{VarName: "mockCheckStatusResponse", PkgName: "adapterdf", TypeName: "CheckStatusResponse", ImportPath: "example.com/app/models/adapterdf", MethodName: "DoTheJobInquiry"},
			{VarName: "mockPaymentDfDoThe", PkgName: "postgre", TypeName: "PaymentDf", ImportPath: "example.com/app/models/postgre", MethodName: "DoTheJobInquiry"},
		},
	}
	cfg := models.GenConfig{
		MainPkg:        "example.com/app",
		CurrentDir:     "/tmp/app",
		TestHelperPath: "example.com/app/tests/helper",
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"Repo.GetPostgre": {
				VarExpr: "mockPostgreRepository",
				Methods: map[string]models.MockMethodSig{
					"FindOneFirstInvoiceDf": {
						Name: "FindOneFirstInvoiceDf",
						Params: []models.MockTypeRef{
							{IsContext: true},
							{PkgName: "postgre", TypeName: "InvoicesDf", ImportPath: "example.com/app/models/postgre", IsPtr: true},
						},
						Results: []models.MockTypeRef{{IsError: true}},
					},
					"CreatePaymentDfAuditLog": {
						Name: "CreatePaymentDfAuditLog",
						Params: []models.MockTypeRef{
							{IsContext: true},
							{PkgName: "postgre", TypeName: "PaymentDfAuditLog", ImportPath: "example.com/app/models/postgre", IsPtr: true},
						},
						Results: []models.MockTypeRef{{IsError: true}},
					},
					"Transaction": {
						Name:    "Transaction",
						Params:  []models.MockTypeRef{{IsGormTxFn: true}},
						Results: []models.MockTypeRef{{IsError: true}},
					},
					"UpdateInvoiceDfTx": {
						Name: "UpdateInvoiceDfTx",
						Params: []models.MockTypeRef{
							{IsContext: true},
							{PkgName: "postgre", TypeName: "InvoicesDf", ImportPath: "example.com/app/models/postgre", IsPtr: true},
							{PkgName: "gorm", TypeName: "DB", ImportPath: "gorm.io/gorm", IsPtr: true},
						},
						Results: []models.MockTypeRef{{IsError: true}},
					},
				},
			},
			"Host.GetAdapterDF": {
				VarExpr: "mockHostAdapterDFInterface",
				Methods: map[string]models.MockMethodSig{
					"CheckStatus": {
						Name: "CheckStatus",
						Params: []models.MockTypeRef{
							{IsContext: true},
							{PkgName: "adapterdf", TypeName: "CheckStatusRequest", ImportPath: "example.com/app/models/adapterdf"},
						},
						Results: []models.MockTypeRef{
							{PkgName: "adapterdf", TypeName: "CheckStatusResponse", ImportPath: "example.com/app/models/adapterdf"},
							{IsError: true},
						},
					},
				},
			},
		},
	}

	f := jen.NewFile("tests")
	stmts := BuildMethodBody("DoTheJobInquiry", bundle, cfg, repo, f)
	out := renderBody(t, stmts, f)

	assert.Contains(t, out, "ctx := context.Background()")
	assert.Contains(t, out, "db, _ := testhelper.MockDBConn(nil, true, false)")
	assert.Contains(t, out, `mockPostgreRepository.On("FindOneFirstInvoiceDf", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {`)
	assert.Contains(t, out, "arg := args.Get(1).(*postgre.InvoicesDf)")
	assert.Contains(t, out, "*arg = mockInvoicesDfDoThe")
	assert.Contains(t, out, `mockHostAdapterDFInterface.On("CheckStatus", mock.Anything, mock.Anything).Return(mockCheckStatusResponse, nil).Once()`)
	assert.Contains(t, out, `mockPostgreRepository.On("CreatePaymentDfAuditLog", mock.Anything, mock.Anything).Return(nil).Once()`)
	assert.Contains(t, out, `mockPostgreRepository.On("Transaction", mock.Anything).Run(func(args mock.Arguments) {`)
	assert.Contains(t, out, "fn := args.Get(0).(func(tx *gorm.DB) error)")
	assert.Contains(t, out, "_ = fn(db)")
	assert.Contains(t, out, `mockPostgreRepository.On("UpdateInvoiceDfTx", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()`)
	assert.Contains(t, out, "// TODO: calls u.TransactionSuccessAndSetPaymentToMars(...)")
	assert.Contains(t, out, "require.NoError(t, usecase.DoTheJobInquiry(ctx, &mockPaymentDfDoThe))")
	assert.Contains(t, out, "mockPostgreRepository.AssertExpectations(t)")
	assert.Contains(t, out, "mockHostAdapterDFInterface.AssertExpectations(t)")
}

func TestBuildMethodBody_FlatFieldReceiver(t *testing.T) {
	src := `package usecase
type approvalUsecase struct {
	approvalRepo any
	db           any
}
func (u *approvalUsecase) UpdateStatus() error {
	_ = u.approvalRepo.FindOne()
	_ = u.db.Transaction(nil)
	return u.saveSchedulerApproval()
}
`
	fn, st, imports := parseSnippetFunc(t, src, "UpdateStatus")
	bundle := &models.UsecaseBundle{
		StructType:        st,
		MethodDecls:       map[string]*ast.FuncDecl{"UpdateStatus": fn},
		MethodToFile:      map[string]string{"UpdateStatus": "approval.go"},
		FileImportsByPath: map[string]map[string]string{"approval.go": imports},
		MergedImports:     imports,
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"approvalRepo": {
				VarExpr: "r.approvalRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"FindOne": {Name: "FindOne", Results: []models.MockTypeRef{{IsError: true}}},
				},
			},
		},
	}

	f := jen.NewFile("tests")
	stmts := BuildMethodBody("UpdateStatus", bundle, models.GenConfig{}, repo, f)
	out := renderBody(t, stmts, f)

	assert.Contains(t, out, `r.approvalRepo.On("FindOne").Return(nil).Once()`)
	assert.Contains(t, out, "// TODO: calls u.saveSchedulerApproval(...)")
	assert.NotContains(t, out, "// TODO: calls u.db")
	assert.Contains(t, out, "require.NoError(t, usecase.UpdateStatus())")
	assert.Contains(t, out, "r.approvalRepo.AssertExpectations(t)")
}
