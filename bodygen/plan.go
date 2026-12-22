package bodygen

import (
	"fmt"
	"go/ast"
	"sort"
	"unicode"
	"unicode/utf8"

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

// Plan holds the Pass-1 call-graph and mock-usage analysis for all scanned usecase methods.
type Plan struct {
	bundle        *models.UsecaseBundle
	cfg           models.GenConfig
	repo          *models.RepoMetadata
	methods       map[string]*methodAnalysis
	calledByOther map[string]bool
	helperSet     map[string]bool
	helperOrder   []string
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

	return p
}

// HelperFuncName returns the reusable mock setup method name for a usecase method.
func HelperFuncName(methodName string) string {
	if methodName == "" {
		return "mockHelper"
	}

	r, size := utf8.DecodeRuneInString(methodName)
	return "mock" + string(unicode.ToUpper(r)) + methodName[size:]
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

	var out []jen.Code
	if hasContextParam(params) {
		out = append(out, jen.Id("ctx").Op(":=").Qual("context", "Background").Params())
	}

	if needsDB {
		targetFile.ImportName(p.cfg.TestHelperPath, "testhelper")
		targetFile.ImportName(gormPkg, "gorm")
		out = append(out, jen.List(jen.Id("db"), jen.Id("_")).Op(":=").Qual(p.cfg.TestHelperPath, "MockDBConn").Params(jen.Nil(), jen.True(), jen.False()))
	}

	var expStmts []jen.Code
	if p.helperSet[methodIdent] {
		expStmts = []jen.Code{p.helperCallStmt(methodIdent)}
	} else {
		expStmts = p.emitMethodSteps(methodIdent, targetFile)
	}

	if len(out) > 0 && len(expStmts) > 0 {
		out = append(out, jen.Line())
	}

	out = append(out, expStmts...)

	if len(out) > 0 {
		out = append(out, jen.Line())
	}

	out = append(out, buildUsecaseInvocation(methodIdent, params, results, p.bundle.ModelVars, targetFile)...)

	if len(usedMocks) > 0 {
		out = append(out, jen.Line())
		for _, varExpr := range usedMocks {
			out = append(out, mockReceiverExpr(varExpr).Dot("AssertExpectations").Params(jen.Id("t")))
		}
	}

	return out
}

func (p *Plan) helperCallStmt(targetMethod string) jen.Code {
	var args []jen.Code
	if p.NeedsDB(targetMethod) {
		args = append(args, jen.Id("db"))
	}

	return jen.Id("r").Dot(HelperFuncName(targetMethod)).Params(args...)
}

func (p *Plan) emitMethodSteps(methodIdent string, targetFile *jen.File) []jen.Code {
	info, ok := p.methods[methodIdent]
	if !ok {
		return nil
	}

	var stmts []jen.Code
	usedMockPkg := false

	for _, step := range info.Steps {
		switch step.Kind {
		case stepMockCall:
			usedMockPkg = true
			expStmt, _ := buildMockExpectation(step.Binding, step.CalledMethod, step.ArgCount, methodIdent, p.bundle.ModelVars, targetFile)
			stmts = append(stmts, expStmt)
		case stepHelperCall:
			if p.helperSet[step.TargetMethod] {
				if p.wouldCycle(methodIdent, step.TargetMethod) {
					stmts = append(stmts, jen.Comment(fmt.Sprintf("TODO: cyclic call %s.%s(...)", step.RecvName, step.TargetMethod)))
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

	if usedMockPkg {
		targetFile.ImportName(mockPkg, "mock")
	}

	return stmts
}

// AppendHelperFuncs emits reusable mock<Method>([db *gorm.DB]) helper methods into each helper's origin test file.
func (p *Plan) AppendHelperFuncs(
	methodFileOrder *[]string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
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

		var params []jen.Code
		if p.NeedsDB(methodName) {
			tf.ImportName(gormPkg, "gorm")
			params = append(params, jen.Id("db").Op("*").Qual(gormPkg, "DB"))
		}

		helperName := HelperFuncName(methodName)
		bodyStmts := p.emitMethodSteps(methodName, tf)
		methodFuncsByOut[outTestName] = append(methodFuncsByOut[outTestName], jen.
			Commentf("%s configures mock expectations for %s.", helperName, methodName).
			Line().
			Func().
			Params(jen.Id("r").Op("*").Id(p.bundle.StructName)).
			Id(helperName).
			Params(params...).
			Block(bodyStmts...).
			Line())
	}
}
