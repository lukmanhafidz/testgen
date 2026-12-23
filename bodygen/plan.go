package bodygen

import (
	"fmt"
	"go/ast"
	"sort"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/helper"
	"github.com/lukmanhafidz/testgen/models"
)

type stepKind int

const (
	stepMockCall stepKind = iota
	stepHelperCall
)

type bodyStep struct {
	Kind         stepKind
	Binding      models.MockBinding
	CalledMethod string
	ArgCount     int
	UsesDB       bool
	TargetMethod string
	RecvName     string
}

type methodAnalysis struct {
	Steps        []bodyStep
	DirectMocks  []string
	DirectUsesDB bool
}

type helperOptField struct {
	StepIndex         int
	FieldName         string
	IsNestedOpts      bool
	NestedType        string
	NestedReturnsBool bool
}

// Plan holds the Pass-1 call-graph and mock-usage analysis for all scanned usecase methods.
type Plan struct {
	bundle        *models.UsecaseBundle
	cfg           models.GenConfig
	repo          *models.RepoMetadata
	methods       map[string]*methodAnalysis
	calledByOther map[string]bool
	helperSet     map[string]bool
	helperOrder   []string
	helperOpts    map[string][]helperOptField
}

// Analyze performs Pass 1 across bundle.MethodDecls to discover cross-calling mock helpers
// and their transitive mock/DB requirements regardless of file order.
func Analyze(bundle *models.UsecaseBundle, cfg models.GenConfig, repo *models.RepoMetadata) *Plan {
	p := &Plan{
		bundle:        bundle,
		cfg:           cfg,
		repo:          repo,
		methods:       map[string]*methodAnalysis{},
		calledByOther: map[string]bool{},
		helperSet:     map[string]bool{},
		helperOpts:    map[string][]helperOptField{},
	}

	structFields := collectStructFieldSet(bundle.StructType)
	names := make([]string, 0, len(bundle.MethodDecls))
	for name := range bundle.MethodDecls {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		p.methods[name] = analyzeMethod(bundle.MethodDecls[name], structFields, repo.MockBindings)
	}

	for caller, info := range p.methods {
		for _, step := range info.Steps {
			if step.Kind != stepHelperCall || step.TargetMethod == caller {
				continue
			}

			if _, exists := p.methods[step.TargetMethod]; exists {
				p.calledByOther[step.TargetMethod] = true
			}
		}
	}

	for _, name := range names {
		if p.calledByOther[name] && p.HasMocks(name) {
			p.helperSet[name] = true
			p.helperOrder = append(p.helperOrder, name)
		}
	}

	for _, name := range p.helperOrder {
		if fields := p.buildHelperOpts(name); len(fields) > 0 {
			p.helperOpts[name] = fields
		}
	}

	return p
}

// HelperFuncName returns the reusable mock setup method name for a usecase method.
func HelperFuncName(methodName string) string {
	if methodName == "" {
		return "mockHelper"
	}

	return "mock" + helper.UpperFirst(methodName)
}

// HelperOptsTypeName returns the optional error-injection struct name for a helper method.
func HelperOptsTypeName(methodName string) string {
	return HelperFuncName(methodName) + "Opts"
}

func uniqueFieldName(base string, counts map[string]int) string {
	counts[base]++
	if counts[base] == 1 {
		return base
	}

	return fmt.Sprintf("%s%d", base, counts[base])
}

func (p *Plan) helperUsesFixture(methodName string) bool {
	info, ok := p.methods[methodName]
	if !ok {
		return false
	}

	for _, step := range info.Steps {
		if step.Kind != stepMockCall {
			continue
		}

		sig, hasSig := step.Binding.Methods[step.CalledMethod]
		if !hasSig {
			continue
		}

		if findGormTxParamIndex(sig.Params) < 0 {
			if _, outRef, ok := findOutParam(step.CalledMethod, sig); ok {
				valRef := outRef
				valRef.IsPtr = false
				if _, found := findMatchingModelVar(valRef, methodName, p.bundle.ModelVars); found {
					return true
				}
			}
		}

		for _, res := range sig.Results {
			if res.IsError || res.IsContext || res.BuiltinName != "" {
				continue
			}

			if _, found := findMatchingModelVar(res, methodName, p.bundle.ModelVars); found {
				return true
			}
		}
	}

	return false
}

func (p *Plan) helperHasErrorStop(methodName string) bool {
	return p.helperHasErrorStopVisit(methodName, map[string]bool{})
}

func (p *Plan) helperHasErrorStopVisit(methodName string, visiting map[string]bool) bool {
	if !p.helperSet[methodName] || visiting[methodName] {
		return false
	}

	info, ok := p.methods[methodName]
	if !ok {
		return false
	}

	visiting[methodName] = true
	defer delete(visiting, methodName)

	for _, step := range info.Steps {
		switch step.Kind {
		case stepMockCall:
			if sig, hasSig := step.Binding.Methods[step.CalledMethod]; hasSig && hasErrorResult(sig.Results) {
				return true
			}
		case stepHelperCall:
			if p.helperSet[step.TargetMethod] && !p.wouldCycle(methodName, step.TargetMethod) && p.helperHasErrorStopVisit(step.TargetMethod, visiting) {
				return true
			}
		}
	}

	return false
}

func (p *Plan) hasHelperOpts(methodName string) bool {
	return p.hasHelperOptsVisit(methodName, map[string]bool{})
}

func (p *Plan) hasHelperOptsVisit(methodName string, visiting map[string]bool) bool {
	if !p.helperSet[methodName] || visiting[methodName] {
		return false
	}

	if p.helperUsesFixture(methodName) {
		return true
	}

	info, ok := p.methods[methodName]
	if !ok {
		return false
	}

	visiting[methodName] = true
	defer delete(visiting, methodName)

	for _, step := range info.Steps {
		switch step.Kind {
		case stepMockCall:
			if sig, hasSig := step.Binding.Methods[step.CalledMethod]; hasSig && hasErrorResult(sig.Results) {
				return true
			}
		case stepHelperCall:
			if p.helperSet[step.TargetMethod] && !p.wouldCycle(methodName, step.TargetMethod) && p.hasHelperOptsVisit(step.TargetMethod, visiting) {
				return true
			}
		}
	}

	return false
}

func (p *Plan) buildHelperOpts(methodName string) []helperOptField {
	info, ok := p.methods[methodName]
	if !ok {
		return nil
	}

	var fields []helperOptField
	counts := map[string]int{}

	for i, step := range info.Steps {
		switch step.Kind {
		case stepMockCall:
			if sig, hasSig := step.Binding.Methods[step.CalledMethod]; hasSig && hasErrorResult(sig.Results) {
				fields = append(fields, helperOptField{
					StepIndex: i,
					FieldName: uniqueFieldName("err"+helper.UpperFirst(step.CalledMethod), counts),
				})
			}
		case stepHelperCall:
			if p.helperSet[step.TargetMethod] && !p.wouldCycle(methodName, step.TargetMethod) && p.hasHelperOpts(step.TargetMethod) {
				fields = append(fields, helperOptField{
					StepIndex:         i,
					FieldName:         uniqueFieldName(helper.LowerFirst(step.TargetMethod)+"Opts", counts),
					IsNestedOpts:      true,
					NestedType:        HelperOptsTypeName(step.TargetMethod),
					NestedReturnsBool: p.helperHasErrorStop(step.TargetMethod),
				})
			}
		}
	}

	return fields
}

func analyzeMethod(fn *ast.FuncDecl, structFields map[string]bool, bindings map[string]models.MockBinding) *methodAnalysis {
	info := &methodAnalysis{}
	if fn == nil || fn.Body == nil || fn.Recv == nil || len(fn.Recv.List) == 0 || len(fn.Recv.List[0].Names) == 0 {
		return info
	}

	recvName := fn.Recv.List[0].Names[0].Name
	seenMocks := map[string]bool{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		if binding, found := matchMockBinding(sel, recvName, bindings); found {
			calledMethod := sel.Sel.Name
			usesDB := false
			if sig, hasSig := binding.Methods[calledMethod]; hasSig && findGormTxParamIndex(sig.Params) >= 0 {
				usesDB = true
				info.DirectUsesDB = true
			}

			if !seenMocks[binding.VarExpr] {
				seenMocks[binding.VarExpr] = true
				info.DirectMocks = append(info.DirectMocks, binding.VarExpr)
			}

			info.Steps = append(info.Steps, bodyStep{
				Kind:         stepMockCall,
				Binding:      binding,
				CalledMethod: calledMethod,
				ArgCount:     len(call.Args),
				UsesDB:       usesDB,
			})
			return true
		}

		if ident, ok := sel.X.(*ast.Ident); ok && ident.Name == recvName && !structFields[sel.Sel.Name] {
			info.Steps = append(info.Steps, bodyStep{
				Kind:         stepHelperCall,
				TargetMethod: sel.Sel.Name,
				RecvName:     recvName,
			})
		}

		return true
	})

	return info
}

// HasMocks reports whether methodName directly or transitively touches at least one mock.
func (p *Plan) HasMocks(methodName string) bool {
	return len(p.UsedMocks(methodName)) > 0
}

// NeedsDB reports whether methodName directly or transitively requires a mock *gorm.DB transaction handle.
func (p *Plan) NeedsDB(methodName string) bool {
	return p.needsDBVisit(methodName, map[string]bool{})
}

func (p *Plan) needsDBVisit(methodName string, visiting map[string]bool) bool {
	if visiting[methodName] {
		return false
	}

	info, ok := p.methods[methodName]
	if !ok {
		return false
	}

	if info.DirectUsesDB {
		return true
	}

	visiting[methodName] = true
	defer delete(visiting, methodName)

	for _, step := range info.Steps {
		if step.Kind == stepHelperCall && p.needsDBVisit(step.TargetMethod, visiting) {
			return true
		}
	}

	return false
}

// UsedMocks returns unique mock receiver expressions used directly or transitively by methodName.
func (p *Plan) UsedMocks(methodName string) []string {
	var out []string
	seen := map[string]bool{}
	p.collectUsedMocks(methodName, map[string]bool{}, seen, &out)
	return out
}

func (p *Plan) collectUsedMocks(methodName string, visiting, seen map[string]bool, out *[]string) {
	if visiting[methodName] {
		return
	}

	info, ok := p.methods[methodName]
	if !ok {
		return
	}

	visiting[methodName] = true
	defer delete(visiting, methodName)

	for _, m := range info.DirectMocks {
		if !seen[m] {
			seen[m] = true
			*out = append(*out, m)
		}
	}

	for _, step := range info.Steps {
		if step.Kind == stepHelperCall {
			p.collectUsedMocks(step.TargetMethod, visiting, seen, out)
		}
	}
}

func (p *Plan) wouldCycle(from, target string) bool {
	if from == target {
		return true
	}

	return p.reachesMethod(target, from, map[string]bool{})
}

func (p *Plan) reachesMethod(cur, goal string, visiting map[string]bool) bool {
	if visiting[cur] {
		return false
	}

	info, ok := p.methods[cur]
	if !ok {
		return false
	}

	visiting[cur] = true
	defer delete(visiting, cur)

	for _, step := range info.Steps {
		if step.Kind != stepHelperCall {
			continue
		}

		if step.TargetMethod == goal {
			return true
		}

		if p.helperSet[step.TargetMethod] && p.reachesMethod(step.TargetMethod, goal, visiting) {
			return true
		}
	}

	return false
}

// BuildMethodBody generates the statements inside RunTest(t, "Success ...", func(t *testing.T) { ... }).
func (p *Plan) BuildMethodBody(methodIdent string, targetFile *jen.File) []jen.Code {
	params, results := extractMethodSignature(methodIdent, p.bundle, p.cfg)
	needsDB := p.NeedsDB(methodIdent)
	usedMocks := p.UsedMocks(methodIdent)
	usedFixture := false

	var expStmts []jen.Code
	if p.helperSet[methodIdent] {
		expStmts = []jen.Code{p.helperCallStmt(methodIdent)}
	} else {
		expStmts = p.emitMethodSteps(methodIdent, targetFile, false, false, false, &usedFixture)
	}

	invokeStmts := buildUsecaseInvocation(methodIdent, params, results, p.bundle.ModelVars, targetFile, &usedFixture)

	var out []jen.Code
	if hasContextParam(params) {
		out = append(out, jen.Id("ctx").Op(":=").Qual("context", "Background").Params())
	}

	if needsDB {
		targetFile.ImportName(p.cfg.TestHelperPath, "testhelper")
		targetFile.ImportName(gormPkg, "gorm")
		out = append(out, jen.List(jen.Id("db"), jen.Id("_")).Op(":=").Qual(p.cfg.TestHelperPath, "MockDBConn").Params(jen.Nil(), jen.True(), jen.False()))
	}

	if usedFixture {
		out = append(out, jen.Id("f").Op(":=").Id(helper.FixtureFuncName(methodIdent)).Params())
	}

	if len(out) > 0 && len(expStmts) > 0 {
		out = append(out, jen.Line())
	}

	out = append(out, expStmts...)

	if len(out) > 0 {
		out = append(out, jen.Line())
	}

	out = append(out, invokeStmts...)

	if len(usedMocks) > 0 {
		out = append(out, jen.Line())
		for _, varExpr := range usedMocks {
			out = append(out, mockReceiverExpr(varExpr).Dot("AssertExpectations").Params(jen.Id("t")))
		}
	}

	return out
}

func (p *Plan) helperCallStmt(targetMethod string, extraArgs ...jen.Code) jen.Code {
	var args []jen.Code
	if p.NeedsDB(targetMethod) {
		args = append(args, jen.Id("db"))
	}

	args = append(args, extraArgs...)
	return jen.Id("r").Dot(HelperFuncName(targetMethod)).Params(args...)
}

func (p *Plan) emitMethodSteps(methodIdent string, targetFile *jen.File, withOpts, withFixture, returnsBool bool, usedFixture *bool) []jen.Code {
	info, ok := p.methods[methodIdent]
	if !ok {
		return nil
	}

	var stmts []jen.Code
	stepFieldByIdx := map[int]helperOptField{}
	if withOpts {
		for _, field := range p.helperOpts[methodIdent] {
			stepFieldByIdx[field.StepIndex] = field
		}

		stmts = append(stmts,
			jen.Var().Id("opt").Id(HelperOptsTypeName(methodIdent)),
			jen.If(jen.Len(jen.Id("opts")).Op(">").Lit(0)).Block(
				jen.Id("opt").Op("=").Id("opts").Index(jen.Lit(0)),
			).Line(),
		)
	}

	if withFixture {
		stmts = append(stmts,
			jen.Id("f").Op(":=").Id(helper.FixtureFuncName(methodIdent)).Params(),
			jen.If(jen.Id("opt").Dot("fixture").Op("!=").Nil()).Block(
				jen.Id("f").Op("=").Op("*").Id("opt").Dot("fixture"),
			).Line(),
		)
	}

	usedMockPkg := false

	for i, step := range info.Steps {
		switch step.Kind {
		case stepMockCall:
			usedMockPkg = true
			optField, hasErr := stepFieldByIdx[i]
			expStmt, _ := buildMockExpectation(step.Binding, step.CalledMethod, step.ArgCount, methodIdent, p.bundle.ModelVars, targetFile, optField.FieldName, usedFixture)
			stmts = append(stmts, expStmt)
			if hasErr {
				stmts = append(stmts, jen.If(jen.Id("opt").Dot(optField.FieldName).Op("!=").Nil()).Block(
					jen.Return(jen.True()),
				).Line())
			}
		case stepHelperCall:
			if p.helperSet[step.TargetMethod] {
				if p.wouldCycle(methodIdent, step.TargetMethod) {
					stmts = append(stmts, jen.Comment(fmt.Sprintf("TODO: cyclic call %s.%s(...)", step.RecvName, step.TargetMethod)))
					continue
				}

				if optField, hasNested := stepFieldByIdx[i]; hasNested {
					if optField.NestedReturnsBool {
						stmts = append(stmts, jen.If(p.helperCallStmt(step.TargetMethod, jen.Id("opt").Dot(optField.FieldName))).Block(
							jen.Return(jen.True()),
						).Line())
						continue
					}

					stmts = append(stmts, p.helperCallStmt(step.TargetMethod, jen.Id("opt").Dot(optField.FieldName)))
					continue
				}

				stmts = append(stmts, p.helperCallStmt(step.TargetMethod))
				continue
			}

			if _, scanned := p.methods[step.TargetMethod]; scanned {
				// Pure logic helper with no mock calls — skip emitting noise.
				continue
			}

			stmts = append(stmts, jen.Comment(fmt.Sprintf("TODO: calls %s.%s(...)", step.RecvName, step.TargetMethod)))
		}
	}

	if returnsBool {
		stmts = append(stmts, jen.Return(jen.False()))
	}

	if usedMockPkg {
		targetFile.ImportName(mockPkg, "mock")
	}

	return stmts
}

// AppendHelperFuncs emits reusable mock<Method>([db *gorm.DB, ][opts ...mock<Method>Opts]) helper methods
// (plus their optional fixture/error-injection structs when applicable) into each helper's origin test file.
func (p *Plan) AppendHelperFuncs(
	methodFileOrder *[]string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
	emittedFixtures map[string]bool,
) {
	defaultMethodFile := helper.PickDefaultMethodFile(p.bundle.FilePaths)

	for _, methodName := range p.helperOrder {
		originSrc := p.bundle.MethodToFile[methodName]
		if originSrc == "" {
			originSrc = defaultMethodFile
		}

		outTestName := helper.OutputTestFileName(originSrc, p.cfg.UsecasePkg)
		tf, exists := methodTestFiles[outTestName]
		if !exists {
			tf = jen.NewFile("tests")
			methodTestFiles[outTestName] = tf
			*methodFileOrder = append(*methodFileOrder, outTestName)
		}

		if emittedFixtures == nil || !emittedFixtures[methodName] {
			if decls := helper.BuildFixtureDecls(methodName, p.bundle.ModelVars, tf); len(decls) > 0 {
				methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], decls...)
				if emittedFixtures != nil {
					emittedFixtures[methodName] = true
				}
			}
		}

		var params []jen.Code
		if p.NeedsDB(methodName) {
			tf.ImportName(gormPkg, "gorm")
			params = append(params, jen.Id("db").Op("*").Qual(gormPkg, "DB"))
		}

		helperName := HelperFuncName(methodName)
		withFixture := p.helperUsesFixture(methodName)
		returnsBool := p.helperHasErrorStop(methodName)
		optFields := p.helperOpts[methodName]
		withOpts := withFixture || len(optFields) > 0

		if withOpts {
			optsType := HelperOptsTypeName(methodName)
			structFields := make([]jen.Code, 0, len(optFields)+1)
			if withFixture {
				structFields = append(structFields, jen.Id("fixture").Op("*").Id(helper.FixtureTypeName(methodName)))
			}

			for _, field := range optFields {
				if field.IsNestedOpts {
					structFields = append(structFields, jen.Id(field.FieldName).Id(field.NestedType))
					continue
				}

				structFields = append(structFields, jen.Id(field.FieldName).Error())
			}

			optsComment := fmt.Sprintf("%s configures error injection for %s.", optsType, helperName)
			if withFixture && len(optFields) > 0 {
				optsComment = fmt.Sprintf("%s configures fixture overrides and error injection for %s.", optsType, helperName)
			} else if withFixture || !returnsBool {
				optsComment = fmt.Sprintf("%s configures fixture overrides for %s.", optsType, helperName)
			}

			methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], jen.
				Comment(optsComment).
				Line().
				Type().Id(optsType).Struct(structFields...).
				Line())

			params = append(params, jen.Id("opts").Op("...").Id(optsType))
		}

		bodyStmts := p.emitMethodSteps(methodName, tf, withOpts, withFixture, returnsBool, nil)
		fnStmt := jen.
			Commentf("%s configures mock expectations for %s.", helperName, methodName).
			Line().
			Func().
			Params(jen.Id("r").Op("*").Id(p.bundle.StructName)).
			Id(helperName).
			Params(params...)
		if returnsBool {
			fnStmt = fnStmt.Bool()
		}

		methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], fnStmt.Block(bodyStmts...).Line())
	}
}
