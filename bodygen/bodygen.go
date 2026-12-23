package bodygen

import (
	"go/ast"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
	"github.com/lukmanhafidz/testgen/resolver"
)

const (
	mockPkg    = "github.com/stretchr/testify/mock"
	assertPkg  = "github.com/stretchr/testify/assert"
	requirePkg = "github.com/stretchr/testify/require"
	gormPkg    = "gorm.io/gorm"
)

// BuildMethodBody generates the statements inside RunTest(t, "Success ...", func(t *testing.T) { ... }).
func BuildMethodBody(
	methodIdent string,
	bundle *models.UsecaseBundle,
	cfg models.GenConfig,
	repo *models.RepoMetadata,
	targetFile *jen.File,
) []jen.Code {
	return Analyze(bundle, cfg, repo).BuildMethodBody(methodIdent, targetFile)
}

func buildMockExpectation(
	binding models.MockBinding,
	calledMethod string,
	argCount int,
	methodIdent string,
	modelVars []models.ModelVar,
	targetFile *jen.File,
	errFieldName string,
	usedFixture *bool,
) (jen.Code, bool) {
	sig, hasSig := binding.Methods[calledMethod]
	onArgs := make([]jen.Code, 0, 1+argCount)
	onArgs = append(onArgs, jen.Lit(calledMethod))
	for i := 0; i < argCount; i++ {
		onArgs = append(onArgs, jen.Qual(mockPkg, "Anything"))
	}

	chain := mockReceiverExpr(binding.VarExpr).Dot("On").Params(onArgs...)
	usesDB := false

	if hasSig {
		if txIdx := findGormTxParamIndex(sig.Params); txIdx >= 0 {
			usesDB = true
			runStmts := []jen.Code{
				jen.Id("fn").Op(":=").Id("args").Dot("Get").Params(jen.Lit(txIdx)).Assert(
					jen.Func().Params(jen.Id("tx").Op("*").Qual(gormPkg, "DB")).Error(),
				),
				jen.Id("_").Op("=").Id("fn").Params(jen.Id("db")),
			}
			if errFieldName != "" {
				runStmts = []jen.Code{
					jen.If(jen.Id("opt").Dot(errFieldName).Op("==").Nil()).Block(runStmts...),
				}
			}

			chain = chain.Dot("Run").Params(jen.Func().Params(jen.Id("args").Qual(mockPkg, "Arguments")).Block(runStmts...))
		} else if outIdx, outRef, ok := findOutParam(calledMethod, sig); ok {
			valRef := outRef
			valRef.IsPtr = false
			runStmts := []jen.Code{
				jen.Id("arg").Op(":=").Id("args").Dot("Get").Params(jen.Lit(outIdx)).Assert(typeCodeForRef(outRef, targetFile)),
				jen.Op("*").Id("arg").Op("=").Add(valueExprForTypeRef(valRef, methodIdent, modelVars, targetFile, usedFixture)),
			}
			if errFieldName != "" {
				runStmts = []jen.Code{
					jen.If(jen.Id("opt").Dot(errFieldName).Op("==").Nil()).Block(runStmts...),
				}
			}

			chain = chain.Dot("Run").Params(jen.Func().Params(jen.Id("args").Qual(mockPkg, "Arguments")).Block(runStmts...))
		}

		if len(sig.Results) > 0 {
			retArgs := make([]jen.Code, 0, len(sig.Results))
			for _, res := range sig.Results {
				if res.IsError && errFieldName != "" {
					retArgs = append(retArgs, jen.Id("opt").Dot(errFieldName))
					continue
				}

				retArgs = append(retArgs, valueExprForTypeRef(res, methodIdent, modelVars, targetFile, usedFixture))
			}

			chain = chain.Dot("Return").Params(retArgs...)
		}
	}

	return chain.Dot("Once").Params(), usesDB
}

func hasErrorResult(results []models.MockTypeRef) bool {
	for _, res := range results {
		if res.IsError {
			return true
		}
	}

	return false
}

func buildUsecaseInvocation(
	methodIdent string,
	params, results []models.MockTypeRef,
	modelVars []models.ModelVar,
	targetFile *jen.File,
	usedFixture *bool,
) []jen.Code {
	callArgs := make([]jen.Code, 0, len(params))
	for _, p := range params {
		callArgs = append(callArgs, valueExprForTypeRef(p, methodIdent, modelVars, targetFile, usedFixture))
	}

	callExpr := jen.Id("usecase").Dot(methodIdent).Params(callArgs...)

	if len(results) == 0 {
		return []jen.Code{callExpr}
	}

	if len(results) == 1 && results[0].IsError {
		targetFile.ImportName(requirePkg, "require")
		return []jen.Code{jen.Qual(requirePkg, "NoError").Params(jen.Id("t"), callExpr)}
	}

	if results[len(results)-1].IsError {
		targetFile.ImportName(requirePkg, "require")
		lhs := make([]jen.Code, 0, len(results))
		for i := 0; i < len(results)-1; i++ {
			lhs = append(lhs, jen.Id("_"))
		}

		lhs = append(lhs, jen.Id("err"))
		return []jen.Code{
			jen.List(lhs...).Op(":=").Add(callExpr),
			jen.Qual(requirePkg, "NoError").Params(jen.Id("t"), jen.Id("err")),
		}
	}

	lhs := make([]jen.Code, 0, len(results))
	lhs = append(lhs, jen.Id("res"))
	for i := 1; i < len(results); i++ {
		lhs = append(lhs, jen.Id("_"))
	}

	assign := jen.List(lhs...).Op(":=").Add(callExpr)
	if results[0].IsPtr || results[0].IsSlice || results[0].BuiltinName == "any" {
		targetFile.ImportName(assertPkg, "assert")
		return []jen.Code{assign, jen.Qual(assertPkg, "NotNil").Params(jen.Id("t"), jen.Id("res"))}
	}

	return []jen.Code{assign, jen.Id("_").Op("=").Id("res")}
}

func matchMockBinding(sel *ast.SelectorExpr, recvName string, bindings map[string]models.MockBinding) (models.MockBinding, bool) {
	if len(bindings) == 0 {
		return models.MockBinding{}, false
	}

	switch x := sel.X.(type) {
	case *ast.SelectorExpr:
		if ident, ok := x.X.(*ast.Ident); ok && ident.Name == recvName {
			b, ok := bindings[x.Sel.Name]
			return b, ok
		}

		if inner, ok := x.X.(*ast.SelectorExpr); ok {
			if ident, ok := inner.X.(*ast.Ident); ok && ident.Name == recvName {
				b, ok := bindings[inner.Sel.Name+"."+x.Sel.Name]
				return b, ok
			}
		}
	case *ast.CallExpr:
		getterSel, ok := x.Fun.(*ast.SelectorExpr)
		if !ok {
			return models.MockBinding{}, false
		}

		fieldSel, ok := getterSel.X.(*ast.SelectorExpr)
		if !ok {
			return models.MockBinding{}, false
		}

		if ident, ok := fieldSel.X.(*ast.Ident); ok && ident.Name == recvName {
			b, ok := bindings[fieldSel.Sel.Name+"."+getterSel.Sel.Name]
			return b, ok
		}
	}

	return models.MockBinding{}, false
}

func findGormTxParamIndex(params []models.MockTypeRef) int {
	for i, p := range params {
		if p.IsGormTxFn {
			return i
		}
	}

	return -1
}

func findOutParam(calledMethod string, sig models.MockMethodSig) (int, models.MockTypeRef, bool) {
	if len(sig.Results) != 1 || !sig.Results[0].IsError || !hasReadPrefix(calledMethod) {
		return -1, models.MockTypeRef{}, false
	}

	for i, p := range sig.Params {
		if p.IsPtr && !(p.ImportPath == gormPkg && p.TypeName == "DB") && p.TypeName != "" {
			return i, p, true
		}
	}

	return -1, models.MockTypeRef{}, false
}

func hasContextParam(params []models.MockTypeRef) bool {
	for _, p := range params {
		if p.IsContext {
			return true
		}
	}

	return false
}

func collectStructFieldSet(st *ast.StructType) map[string]bool {
	fields := map[string]bool{}
	if st == nil || st.Fields == nil {
		return fields
	}

	for _, f := range st.Fields.List {
		for _, ident := range f.Names {
			fields[ident.Name] = true
		}
	}

	return fields
}

func extractMethodSignature(methodIdent string, bundle *models.UsecaseBundle, cfg models.GenConfig) ([]models.MockTypeRef, []models.MockTypeRef) {
	var fnType *ast.FuncType
	imports := bundle.MergedImports

	if fn := bundle.MethodDecls[methodIdent]; fn != nil && fn.Type != nil {
		fnType = fn.Type
		if srcFile := bundle.MethodToFile[methodIdent]; srcFile != "" {
			if srcImports, ok := bundle.FileImportsByPath[srcFile]; ok {
				imports = srcImports
			}
		}
	} else if bundle.InterfaceType != nil && bundle.InterfaceType.Methods != nil {
		for _, m := range bundle.InterfaceType.Methods.List {
			if len(m.Names) > 0 && m.Names[0].Name == methodIdent {
				if ft, ok := m.Type.(*ast.FuncType); ok {
					fnType = ft
				}

				break
			}
		}
	}

	if fnType == nil {
		return nil, nil
	}

	params := parseFieldListRefs(fnType.Params, imports, cfg.MainPkg, cfg.CurrentDir)
	results := parseFieldListRefs(fnType.Results, imports, cfg.MainPkg, cfg.CurrentDir)
	return params, results
}

func parseFieldListRefs(fl *ast.FieldList, imports map[string]string, mainPkg, currentDir string) []models.MockTypeRef {
	if fl == nil {
		return nil
	}

	var out []models.MockTypeRef
	for _, f := range fl.List {
		ref := resolver.ParseTypeRef(f.Type, imports, mainPkg, currentDir)
		count := len(f.Names)
		if count == 0 {
			count = 1
		}

		for i := 0; i < count; i++ {
			out = append(out, ref)
		}
	}

	return out
}
