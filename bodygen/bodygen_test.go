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
			{VarName: "invoicesDf", PkgName: "postgre", TypeName: "InvoicesDf", ImportPath: "example.com/app/models/postgre", MethodName: "DoTheJobInquiry"},
			{VarName: "checkStatusResponse", PkgName: "adapterdf", TypeName: "CheckStatusResponse", ImportPath: "example.com/app/models/adapterdf", MethodName: "DoTheJobInquiry"},
			{VarName: "paymentDf", PkgName: "postgre", TypeName: "PaymentDf", ImportPath: "example.com/app/models/postgre", MethodName: "DoTheJobInquiry"},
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
				VarExpr: "r.postgreRepository",
				IsField: true,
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
				VarExpr: "r.hostAdapterDFInterface",
				IsField: true,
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
	assert.Contains(t, out, "f := newDoTheJobInquiryFixture()")
	assert.Contains(t, out, `r.postgreRepository.On("FindOneFirstInvoiceDf", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {`)
	assert.Contains(t, out, "arg := args.Get(1).(*postgre.InvoicesDf)")
	assert.Contains(t, out, "*arg = f.invoicesDf")
	assert.Contains(t, out, `r.hostAdapterDFInterface.On("CheckStatus", mock.Anything, mock.Anything).Return(f.checkStatusResponse, nil).Once()`)
	assert.Contains(t, out, `r.postgreRepository.On("CreatePaymentDfAuditLog", mock.Anything, mock.Anything).Return(nil).Once()`)
	assert.Contains(t, out, `r.postgreRepository.On("Transaction", mock.Anything).Run(func(args mock.Arguments) {`)
	assert.Contains(t, out, "fn := args.Get(0).(func(tx *gorm.DB) error)")
	assert.Contains(t, out, "_ = fn(db)")
	assert.Contains(t, out, `r.postgreRepository.On("UpdateInvoiceDfTx", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()`)
	assert.Contains(t, out, "// TODO: calls u.TransactionSuccessAndSetPaymentToMars(...)")
	assert.Contains(t, out, "require.NoError(t, usecase.DoTheJobInquiry(ctx, &f.paymentDf))")
	assert.Contains(t, out, "r.postgreRepository.AssertExpectations(t)")
	assert.Contains(t, out, "r.hostAdapterDFInterface.AssertExpectations(t)")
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

	assert.NotContains(t, out, "newUpdateStatusFixture")
	assert.Contains(t, out, `r.approvalRepo.On("FindOne").Return(nil).Once()`)
	assert.Contains(t, out, "// TODO: calls u.saveSchedulerApproval(...)")
	assert.NotContains(t, out, "// TODO: calls u.db")
	assert.Contains(t, out, "require.NoError(t, usecase.UpdateStatus())")
	assert.Contains(t, out, "r.approvalRepo.AssertExpectations(t)")
}

func TestPlan_TwoPassHelpersAndPureLogicFiltering(t *testing.T) {
	inquirySrc := `package usecases
import "context"
type usecase struct {
	Repo any
	Host any
}
func (u *usecase) DoTheJobInquiry(ctx context.Context) error {
	u.validateInput()
	if err := u.Repo.GetPostgre().Ping(ctx); err != nil {
		return err
	}
	if err := u.TransactionSuccessAndSetPaymentToMars(ctx); err != nil {
		return err
	}
	return u.ExternalHelper(ctx)
}
func (u *usecase) validateInput() bool {
	return true
}
`
	paymentSrc := `package usecases
import "context"
type usecase struct {
	Repo any
	Host any
}
func (u *usecase) TransactionSuccessAndSetPaymentToMars(ctx context.Context) error {
	return u.Host.GetMarsHost().SetDfStatus(ctx)
}
`
	inquiryFn, st, inquiryImports := parseSnippetFunc(t, inquirySrc, "DoTheJobInquiry")
	validateFn, _, _ := parseSnippetFunc(t, inquirySrc, "validateInput")
	paymentFn, _, paymentImports := parseSnippetFunc(t, paymentSrc, "TransactionSuccessAndSetPaymentToMars")

	bundle := &models.UsecaseBundle{
		FilePaths:  []string{"usecases/v1/inquiry.go", "usecases/v1/payment.go"},
		StructType: st,
		StructName: "usecaseTestMocks",
		MethodDecls: map[string]*ast.FuncDecl{
			"DoTheJobInquiry":                       inquiryFn,
			"validateInput":                         validateFn,
			"TransactionSuccessAndSetPaymentToMars": paymentFn,
		},
		MethodToFile: map[string]string{
			"DoTheJobInquiry":                       "usecases/v1/inquiry.go",
			"validateInput":                         "usecases/v1/inquiry.go",
			"TransactionSuccessAndSetPaymentToMars": "usecases/v1/payment.go",
		},
		FileImportsByPath: map[string]map[string]string{
			"usecases/v1/inquiry.go": inquiryImports,
			"usecases/v1/payment.go": paymentImports,
		},
		MergedImports: inquiryImports,
	}
	cfg := models.GenConfig{
		UsecasePkg:     "usecases",
		TestHelperPath: "example.com/app/tests/helper",
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"Repo.GetPostgre": {
				VarExpr: "r.postgreRepository",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"Ping": {Name: "Ping", Params: []models.MockTypeRef{{IsContext: true}}, Results: []models.MockTypeRef{{IsError: true}}},
				},
			},
			"Host.GetMarsHost": {
				VarExpr: "r.hostMarsInterface",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"SetDfStatus": {Name: "SetDfStatus", Params: []models.MockTypeRef{{IsContext: true}}, Results: []models.MockTypeRef{{IsError: true}}},
				},
			},
		},
	}

	plan := Analyze(bundle, cfg, repo)

	assert.True(t, plan.helperSet["TransactionSuccessAndSetPaymentToMars"])
	assert.False(t, plan.helperSet["validateInput"])
	assert.False(t, plan.helperSet["DoTheJobInquiry"])

	// Caller body calls helper, skips pure logic helper, TODOs unscanned helper, and asserts transitive mocks.
	inquiryFile := jen.NewFile("tests")
	inquiryOut := renderBody(t, plan.BuildMethodBody("DoTheJobInquiry", inquiryFile), inquiryFile)
	assert.Contains(t, inquiryOut, `r.postgreRepository.On("Ping", mock.Anything).Return(nil).Once()`)
	assert.Contains(t, inquiryOut, "r.mockTransactionSuccessAndSetPaymentToMars()")
	assert.NotContains(t, inquiryOut, "validateInput")
	assert.Contains(t, inquiryOut, "// TODO: calls u.ExternalHelper(...)")
	assert.Contains(t, inquiryOut, "r.postgreRepository.AssertExpectations(t)")
	assert.Contains(t, inquiryOut, "r.hostMarsInterface.AssertExpectations(t)")

	// Origin method test reuses the helper without duplicating .On("SetDfStatus", ...).
	paymentFile := jen.NewFile("tests")
	paymentOut := renderBody(t, plan.BuildMethodBody("TransactionSuccessAndSetPaymentToMars", paymentFile), paymentFile)
	assert.Contains(t, paymentOut, "r.mockTransactionSuccessAndSetPaymentToMars()")
	assert.NotContains(t, paymentOut, `.On("SetDfStatus"`)
	assert.Contains(t, paymentOut, "r.hostMarsInterface.AssertExpectations(t)")

	// AppendHelperFuncs emits the helper in payment_test.go (the origin file).
	fileOrder := []string{"inquiry_test.go", "payment_test.go"}
	testFiles := map[string]*jen.File{
		"inquiry_test.go": jen.NewFile("tests"),
		"payment_test.go": jen.NewFile("tests"),
	}
	funcsByOut := map[string][]jen.Code{}
	plan.AppendHelperFuncs(&fileOrder, testFiles, funcsByOut, nil)

	require.Len(t, funcsByOut["payment_test.go"], 2)
	require.Empty(t, funcsByOut["inquiry_test.go"])
	for _, fn := range funcsByOut["payment_test.go"] {
		testFiles["payment_test.go"].Add(fn)
	}

	var helperBuf bytes.Buffer
	require.NoError(t, testFiles["payment_test.go"].Render(&helperBuf))
	helperOut := helperBuf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "payment_test.go", helperOut, goparser.AllErrors)
	require.NoError(t, err, helperOut)
	assert.Contains(t, helperOut, "// mockTransactionSuccessAndSetPaymentToMarsOpts configures error injection for mockTransactionSuccessAndSetPaymentToMars.")
	assert.Contains(t, helperOut, "type mockTransactionSuccessAndSetPaymentToMarsOpts struct {")
	assert.NotContains(t, helperOut, "fixture ")
	assert.Contains(t, helperOut, "errSetDfStatus error")
	assert.Contains(t, helperOut, "// mockTransactionSuccessAndSetPaymentToMars configures mock expectations for TransactionSuccessAndSetPaymentToMars.")
	assert.Contains(t, helperOut, "func (r *usecaseTestMocks) mockTransactionSuccessAndSetPaymentToMars(opts ...mockTransactionSuccessAndSetPaymentToMarsOpts) bool {")
	assert.Contains(t, helperOut, "var opt mockTransactionSuccessAndSetPaymentToMarsOpts")
	assert.Contains(t, helperOut, "if len(opts) > 0 {")
	assert.Contains(t, helperOut, `r.hostMarsInterface.On("SetDfStatus", mock.Anything).Return(opt.errSetDfStatus).Once()`)
	assert.Contains(t, helperOut, "if opt.errSetDfStatus != nil {\n\t\treturn true\n\t}\n\n\treturn false")
	assert.Contains(t, helperOut, "}\n\n// mockTransactionSuccessAndSetPaymentToMars configures mock expectations")
	assert.NotContains(t, helperOut, "}\nfunc ")
	assert.NotContains(t, helperOut, "}\n//")
}

func TestPlan_HelperNeedsDB(t *testing.T) {
	src := `package usecase
import "gorm.io/gorm"
type approvalUsecase struct {
	approvalRepo any
}
func (u *approvalUsecase) UpdateStatus() error {
	return u.saveSchedulerApproval()
}
func (u *approvalUsecase) saveSchedulerApproval() error {
	return u.approvalRepo.Transaction(func(tx *gorm.DB) error {
		return nil
	})
}
`
	updateFn, st, imports := parseSnippetFunc(t, src, "UpdateStatus")
	saveFn, _, _ := parseSnippetFunc(t, src, "saveSchedulerApproval")

	bundle := &models.UsecaseBundle{
		FilePaths:  []string{"approval.go"},
		StructType: st,
		StructName: "approvalTestRepo",
		MethodDecls: map[string]*ast.FuncDecl{
			"UpdateStatus":          updateFn,
			"saveSchedulerApproval": saveFn,
		},
		MethodToFile: map[string]string{
			"UpdateStatus":          "approval.go",
			"saveSchedulerApproval": "approval.go",
		},
		FileImportsByPath: map[string]map[string]string{"approval.go": imports},
		MergedImports:     imports,
	}
	cfg := models.GenConfig{
		UsecasePkg:     "usecase",
		TestHelperPath: "example.com/app/tests/helper",
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"approvalRepo": {
				VarExpr: "r.approvalRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"Transaction": {
						Name:    "Transaction",
						Params:  []models.MockTypeRef{{IsGormTxFn: true}},
						Results: []models.MockTypeRef{{IsError: true}},
					},
				},
			},
		},
	}

	plan := Analyze(bundle, cfg, repo)
	assert.True(t, plan.NeedsDB("UpdateStatus"))
	assert.True(t, plan.NeedsDB("saveSchedulerApproval"))

	callerFile := jen.NewFile("tests")
	callerOut := renderBody(t, plan.BuildMethodBody("UpdateStatus", callerFile), callerFile)
	assert.Contains(t, callerOut, "db, _ := testhelper.MockDBConn(nil, true, false)")
	assert.Contains(t, callerOut, "r.mockSaveSchedulerApproval(db)")

	fileOrder := []string{"approval_test.go"}
	testFiles := map[string]*jen.File{"approval_test.go": jen.NewFile("tests")}
	funcsByOut := map[string][]jen.Code{}
	plan.AppendHelperFuncs(&fileOrder, testFiles, funcsByOut, nil)
	testFiles["approval_test.go"].Add(funcsByOut["approval_test.go"]...)
	var buf bytes.Buffer
	require.NoError(t, testFiles["approval_test.go"].Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "approval_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)
	assert.Contains(t, out, "type mockSaveSchedulerApprovalOpts struct {")
	assert.Contains(t, out, "errTransaction error")
	assert.Contains(t, out, "func (r *approvalTestRepo) mockSaveSchedulerApproval(db *gorm.DB, opts ...mockSaveSchedulerApprovalOpts) bool {")
	assert.Contains(t, out, "if opt.errTransaction == nil {")
	assert.Contains(t, out, `.Return(opt.errTransaction).Once()`)
	assert.Contains(t, out, "if opt.errTransaction != nil {")
}

func TestPlan_HelperOpts_MultiStepDuplicateAndNested(t *testing.T) {
	src := `package usecase
import (
	"context"
	"example.com/app/models/postgre"
)
type orderUsecase struct {
	orderRepo any
	marsHost  any
}
func (u *orderUsecase) ProcessOrder(ctx context.Context) error {
	return u.helperA(ctx)
}
func (u *orderUsecase) helperA(ctx context.Context) error {
	var inv postgre.Invoice
	if err := u.orderRepo.FindInvoice(ctx, &inv); err != nil {
		return err
	}
	if err := u.orderRepo.UpdateInvoice(ctx); err != nil {
		return err
	}
	if err := u.orderRepo.UpdateInvoice(ctx); err != nil {
		return err
	}
	u.orderRepo.LogMetric(ctx)
	return u.helperB(ctx)
}
func (u *orderUsecase) helperB(ctx context.Context) error {
	return u.marsHost.NotifyMars(ctx)
}
`
	procFn, st, imports := parseSnippetFunc(t, src, "ProcessOrder")
	helperAFn, _, _ := parseSnippetFunc(t, src, "helperA")
	helperBFn, _, _ := parseSnippetFunc(t, src, "helperB")

	bundle := &models.UsecaseBundle{
		FilePaths:  []string{"order.go"},
		StructType: st,
		StructName: "orderTestRepo",
		MethodDecls: map[string]*ast.FuncDecl{
			"ProcessOrder": procFn,
			"helperA":      helperAFn,
			"helperB":      helperBFn,
		},
		MethodToFile: map[string]string{
			"ProcessOrder": "order.go",
			"helperA":      "order.go",
			"helperB":      "order.go",
		},
		FileImportsByPath: map[string]map[string]string{"order.go": imports},
		MergedImports:     imports,
		ModelVars: []models.ModelVar{
			{VarName: "invoice", PkgName: "postgre", TypeName: "Invoice", ImportPath: "example.com/app/models/postgre", ModelKey: "postgre.Invoice", MethodName: "helperA"},
		},
	}
	cfg := models.GenConfig{
		UsecasePkg:     "usecase",
		TestHelperPath: "example.com/app/tests/helper",
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"orderRepo": {
				VarExpr: "r.orderRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"FindInvoice": {
						Name: "FindInvoice",
						Params: []models.MockTypeRef{
							{IsContext: true},
							{PkgName: "postgre", TypeName: "Invoice", ImportPath: "example.com/app/models/postgre", IsPtr: true},
						},
						Results: []models.MockTypeRef{{IsError: true}},
					},
					"UpdateInvoice": {
						Name:    "UpdateInvoice",
						Params:  []models.MockTypeRef{{IsContext: true}},
						Results: []models.MockTypeRef{{IsError: true}},
					},
					"LogMetric": {
						Name:   "LogMetric",
						Params: []models.MockTypeRef{{IsContext: true}},
					},
				},
			},
			"marsHost": {
				VarExpr: "r.marsHost",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"NotifyMars": {
						Name:    "NotifyMars",
						Params:  []models.MockTypeRef{{IsContext: true}},
						Results: []models.MockTypeRef{{IsError: true}},
					},
				},
			},
		},
	}

	plan := Analyze(bundle, cfg, repo)
	fileOrder := []string{"order_test.go"}
	testFiles := map[string]*jen.File{"order_test.go": jen.NewFile("tests")}
	funcsByOut := map[string][]jen.Code{}
	plan.AppendHelperFuncs(&fileOrder, testFiles, funcsByOut, nil)
	for _, fn := range funcsByOut["order_test.go"] {
		testFiles["order_test.go"].Add(fn)
	}

	var buf bytes.Buffer
	require.NoError(t, testFiles["order_test.go"].Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "order_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)

	assert.Contains(t, out, "type helperAFixture struct {")
	assert.Contains(t, out, "func newHelperAFixture() helperAFixture {")
	assert.Contains(t, out, "type mockHelperAOpts struct {")
	assert.Contains(t, out, "fixture")
	assert.Contains(t, out, "*helperAFixture")
	assert.Contains(t, out, "errFindInvoice")
	assert.Contains(t, out, "errUpdateInvoice")
	assert.Contains(t, out, "errUpdateInvoice2")
	assert.Contains(t, out, "helperBOpts")
	assert.Contains(t, out, "mockHelperBOpts")
	assert.NotContains(t, out, "errLogMetric")
	assert.Contains(t, out, "f := newHelperAFixture()")
	assert.Contains(t, out, "if opt.fixture != nil {\n\t\tf = *opt.fixture\n\t}")
	assert.Contains(t, out, "if opt.errFindInvoice == nil {")
	assert.Contains(t, out, "*arg = f.invoice")
	assert.Contains(t, out, `r.orderRepo.On("UpdateInvoice", mock.Anything).Return(opt.errUpdateInvoice).Once()`)
	assert.Contains(t, out, `r.orderRepo.On("UpdateInvoice", mock.Anything).Return(opt.errUpdateInvoice2).Once()`)
	assert.Contains(t, out, `r.orderRepo.On("LogMetric", mock.Anything).Once()`)
	assert.Contains(t, out, "if r.mockHelperB(opt.helperBOpts) {\n\t\treturn true\n\t}")
	assert.Contains(t, out, "}\n\n\treturn false")
	assert.Contains(t, out, "type mockHelperBOpts struct {")
	assert.Contains(t, out, "errNotifyMars error")
}

func TestPlan_HelperWithoutErrorReturns_NoOptsStruct(t *testing.T) {
	src := `package usecase
import "context"
type orderUsecase struct {
	orderRepo any
}
func (u *orderUsecase) ProcessOrder(ctx context.Context) {
	u.recordMetric(ctx)
}
func (u *orderUsecase) recordMetric(ctx context.Context) {
	u.orderRepo.LogMetric(ctx)
}
`
	procFn, st, imports := parseSnippetFunc(t, src, "ProcessOrder")
	recFn, _, _ := parseSnippetFunc(t, src, "recordMetric")

	bundle := &models.UsecaseBundle{
		FilePaths:  []string{"order.go"},
		StructType: st,
		StructName: "orderTestRepo",
		MethodDecls: map[string]*ast.FuncDecl{
			"ProcessOrder": procFn,
			"recordMetric": recFn,
		},
		MethodToFile: map[string]string{
			"ProcessOrder": "order.go",
			"recordMetric": "order.go",
		},
		FileImportsByPath: map[string]map[string]string{"order.go": imports},
		MergedImports:     imports,
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"orderRepo": {
				VarExpr: "r.orderRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"LogMetric": {
						Name:   "LogMetric",
						Params: []models.MockTypeRef{{IsContext: true}},
					},
				},
			},
		},
	}

	plan := Analyze(bundle, models.GenConfig{UsecasePkg: "usecase"}, repo)
	assert.True(t, plan.helperSet["recordMetric"])
	assert.Empty(t, plan.helperOpts["recordMetric"])

	fileOrder := []string{"order_test.go"}
	testFiles := map[string]*jen.File{"order_test.go": jen.NewFile("tests")}
	funcsByOut := map[string][]jen.Code{}
	plan.AppendHelperFuncs(&fileOrder, testFiles, funcsByOut, nil)
	require.Len(t, funcsByOut["order_test.go"], 1)
	testFiles["order_test.go"].Add(funcsByOut["order_test.go"]...)

	var buf bytes.Buffer
	require.NoError(t, testFiles["order_test.go"].Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "order_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)
	assert.NotContains(t, out, "Opts")
	assert.Contains(t, out, "func (r *orderTestRepo) mockRecordMetric() {")
	assert.Contains(t, out, `r.orderRepo.On("LogMetric", mock.Anything).Once()`)
}

func TestPlan_HelperWithFixtureOnly_NoBoolReturn(t *testing.T) {
	src := `package usecase
import (
	"context"
	"example.com/app/models/postgre"
)
type orderUsecase struct {
	orderRepo any
}
func (u *orderUsecase) ProcessOrder(ctx context.Context) {
	u.parentHelper(ctx)
}
func (u *orderUsecase) parentHelper(ctx context.Context) {
	u.loadOrder(ctx)
}
func (u *orderUsecase) loadOrder(ctx context.Context) postgre.Order {
	return u.orderRepo.LoadOrder(ctx)
}
`
	procFn, st, imports := parseSnippetFunc(t, src, "ProcessOrder")
	parentFn, _, _ := parseSnippetFunc(t, src, "parentHelper")
	loadFn, _, _ := parseSnippetFunc(t, src, "loadOrder")

	bundle := &models.UsecaseBundle{
		FilePaths:  []string{"order.go"},
		StructType: st,
		StructName: "orderTestRepo",
		MethodDecls: map[string]*ast.FuncDecl{
			"ProcessOrder": procFn,
			"parentHelper": parentFn,
			"loadOrder":    loadFn,
		},
		MethodToFile: map[string]string{
			"ProcessOrder": "order.go",
			"parentHelper": "order.go",
			"loadOrder":    "order.go",
		},
		FileImportsByPath: map[string]map[string]string{"order.go": imports},
		MergedImports:     imports,
		ModelVars: []models.ModelVar{
			{VarName: "order", PkgName: "postgre", TypeName: "Order", ImportPath: "example.com/app/models/postgre", ModelKey: "postgre.Order", MethodName: "loadOrder"},
		},
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"orderRepo": {
				VarExpr: "r.orderRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"LoadOrder": {
						Name:    "LoadOrder",
						Params:  []models.MockTypeRef{{IsContext: true}},
						Results: []models.MockTypeRef{{PkgName: "postgre", TypeName: "Order", ImportPath: "example.com/app/models/postgre"}},
					},
				},
			},
		},
	}

	plan := Analyze(bundle, models.GenConfig{UsecasePkg: "usecase"}, repo)
	fileOrder := []string{"order_test.go"}
	testFiles := map[string]*jen.File{"order_test.go": jen.NewFile("tests")}
	funcsByOut := map[string][]jen.Code{}
	plan.AppendHelperFuncs(&fileOrder, testFiles, funcsByOut, nil)
	for _, fn := range funcsByOut["order_test.go"] {
		testFiles["order_test.go"].Add(fn)
	}

	var buf bytes.Buffer
	require.NoError(t, testFiles["order_test.go"].Render(&buf))
	out := buf.String()
	_, err := goparser.ParseFile(token.NewFileSet(), "order_test.go", out, goparser.AllErrors)
	require.NoError(t, err, out)

	assert.Contains(t, out, "type loadOrderFixture struct {")
	assert.Contains(t, out, "type mockLoadOrderOpts struct {")
	assert.Contains(t, out, "fixture *loadOrderFixture")
	assert.Contains(t, out, "func (r *orderTestRepo) mockLoadOrder(opts ...mockLoadOrderOpts) {")
	assert.NotContains(t, out, "mockLoadOrder(opts ...mockLoadOrderOpts) bool")
	assert.Contains(t, out, `r.orderRepo.On("LoadOrder", mock.Anything).Return(f.order).Once()`)
	assert.Contains(t, out, "func (r *orderTestRepo) mockParentHelper(opts ...mockParentHelperOpts) {")
	assert.Contains(t, out, "\tr.mockLoadOrder(opt.loadOrderOpts)")
	assert.NotContains(t, out, "if r.mockLoadOrder")
}

func TestBuildMethodBody_UnusedModelVars_DoesNotEmitUnusedFixture(t *testing.T) {
	src := `package usecase
type orderUsecase struct {
	orderRepo any
}
func (u *orderUsecase) Ping() error {
	return u.orderRepo.Ping()
}
`
	fn, st, imports := parseSnippetFunc(t, src, "Ping")
	bundle := &models.UsecaseBundle{
		StructType:        st,
		MethodDecls:       map[string]*ast.FuncDecl{"Ping": fn},
		MethodToFile:      map[string]string{"Ping": "order.go"},
		FileImportsByPath: map[string]map[string]string{"order.go": imports},
		MergedImports:     imports,
		ModelVars: []models.ModelVar{
			{VarName: "unusedModel", PkgName: "model", TypeName: "UnusedModel", ModelKey: "model.UnusedModel", MethodName: "Ping"},
		},
	}
	repo := &models.RepoMetadata{
		MockBindings: map[string]models.MockBinding{
			"orderRepo": {
				VarExpr: "r.orderRepo",
				IsField: true,
				Methods: map[string]models.MockMethodSig{
					"Ping": {Name: "Ping", Results: []models.MockTypeRef{{IsError: true}}},
				},
			},
		},
	}

	f := jen.NewFile("tests")
	out := renderBody(t, BuildMethodBody("Ping", bundle, models.GenConfig{}, repo, f), f)
	assert.NotContains(t, out, "newPingFixture")
	assert.Contains(t, out, `r.orderRepo.On("Ping").Return(nil).Once()`)
}
