package helper

import (
	"flag"
	"fmt"
	"go/ast"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/constants"
	"github.com/lukmanhafidz/testgen/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	FileName   = ""
	FileNames  []string
	Package    = ""
	MockInputs []string
	ScanMocks  = true
)

type multiStringFlag []string

func (m *multiStringFlag) String() string {
	return strings.Join(*m, ",")
}

func (m *multiStringFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			*m = append(*m, trimmed)
		}
	}
	return nil
}

func ReadExprType(expr ast.Expr, result map[string]string) {

	switch t := expr.(type) {

	case *ast.SelectorExpr:
		// model.User
		if pkg, ok := t.X.(*ast.Ident); ok {
			result[pkg.Name+"."+t.Sel.Name] = ""
		}

	case *ast.StarExpr:
		// *model.User
		ReadExprType(t.X, result)

	case *ast.ArrayType:
		// []model.User
		ReadExprType(t.Elt, result)

	case *ast.MapType:
		ReadExprType(t.Key, result)
		ReadExprType(t.Value, result)

	case *ast.Ellipsis:
		ReadExprType(t.Elt, result)

	case *ast.IndexExpr:
		// dto.Response[models.DataHealthCheck]
		ReadExprType(t.Index, result)

	case *ast.IndexListExpr:
		// Generic[T1, T2]
		for _, idx := range t.Indices {
			ReadExprType(idx, result)
		}
	}
}

var excludedLibPrefixes = []string{
	"gorm.io/",
	"github.com/gofiber/",
	"github.com/gin-gonic/",
	"github.com/labstack/",
	"github.com/google/uuid",
	"github.com/sirupsen/logrus",
	"go.uber.org/",
	"github.com/rs/zerolog",
	"github.com/stretchr/",
	"github.com/DATA-DOG/",
	"github.com/agiledragon/",
	"github.com/go-playground/",
	"github.com/jackc/",
	"github.com/lib/pq",
	"github.com/jinzhu/",
	"github.com/json-iterator/",
	"github.com/valyala/",
	"github.com/redis/",
	"github.com/go-redis/",
	"golang.org/x/",
	"google.golang.org/",
	"gopkg.in/",
}

var excludedNonModelSuffixes = []string{
	"/constant",
	"/constants",
	"/common",
	"/repository",
	"/mocks",
	"/helper",
	"/helpers",
}

var excludedLibNames = map[string]bool{
	"assert":           true,
	"bytes":            true,
	"common":           true,
	"constant":         true,
	"constantInternal": true,
	"constantShared":   true,
	"constants":        true,
	"context":          true,
	"errors":           true,
	"errz":             true,
	"fiber":            true,
	"fmt":              true,
	"gorm":             true,
	"helper":           true,
	"helpers":          true,
	"http":             true,
	"io":               true,
	"json":             true,
	"logrus":           true,
	"math":             true,
	"mock":             true,
	"mocks":            true,
	"os":               true,
	"repository":       true,
	"require":          true,
	"sort":             true,
	"sql":              true,
	"strconv":          true,
	"strings":          true,
	"sync":             true,
	"testing":          true,
	"time":             true,
	"utils":            true,
	"uuid":             true,
	"zap":              true,
	"zerolog":          true,
}

// IsExcludedLibraryName reports whether an unresolved package identifier belongs to a stdlib, library, or helper package.
func IsExcludedLibraryName(pkgName string) bool {
	return excludedLibNames[pkgName]
}

// IsExcludedLibrary reports whether an import path is a stdlib, third-party library, or non-model package.
func IsExcludedLibrary(importPath string) bool {
	if importPath == "" || importPath == "struct" {
		return true
	}

	if _, err := os.Stat(filepath.Join(runtime.GOROOT(), "src", filepath.FromSlash(importPath))); err == nil {
		return true
	}

	for _, prefix := range excludedLibPrefixes {
		if strings.HasPrefix(importPath, prefix) {
			return true
		}
	}

	for _, suffix := range excludedNonModelSuffixes {
		if strings.HasSuffix(importPath, suffix) {
			return true
		}
	}

	return false
}

func sortedModelKeys(models map[string]string) []string {
	keys := make([]string, 0, len(models))
	for k := range models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// FormatSuccessTestName builds a human-readable "Success <Words>" subtest name from a method name.
func FormatSuccessTestName(methodName string) string {
	trimmed := methodName
	for _, suffix := range []string{"Usecase", "UseCase", "usecase"} {
		if strings.HasSuffix(trimmed, suffix) {
			trimmed = strings.TrimSuffix(trimmed, suffix)
			break
		}
	}

	words := splitIdentifierWords(trimmed)
	if len(words) == 0 {
		return "Success"
	}

	for i, w := range words {
		runes := []rune(w)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	return "Success " + strings.Join(words, " ")
}

// ExtractMethodSuffix extracts up to 2 PascalCase words from a method name.
func ExtractMethodSuffix(name string) string {
	trimmed := strings.TrimRight(name, "0123456789")
	for _, suffix := range []string{"Usecase", "UseCase", "usecase", "TestRepo"} {
		if strings.HasSuffix(trimmed, suffix) {
			trimmed = strings.TrimSuffix(trimmed, suffix)
			break
		}
	}

	words := splitIdentifierWords(trimmed)
	if len(words) == 0 {
		return ""
	}
	if len(words) > 2 {
		words = words[:2]
	}

	var out strings.Builder
	for _, w := range words {
		runes := []rune(w)
		runes[0] = unicode.ToUpper(runes[0])
		out.WriteString(string(runes))
	}
	return out.String()
}

func splitIdentifierWords(s string) []string {
	var words []string
	var cur []rune
	runes := []rune(s)

	for i, r := range runes {
		if r == '_' || r == '-' || r == '.' || unicode.IsSpace(r) {
			if len(cur) > 0 {
				words = append(words, string(cur))
				cur = nil
			}
			continue
		}
		if len(cur) > 0 && unicode.IsUpper(r) {
			prev := cur[len(cur)-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				words = append(words, string(cur))
				cur = nil
			}
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		words = append(words, string(cur))
	}
	return words
}

// BuildMockVarName builds the mock variable name, appending the usecase suffix unless already present.
func BuildMockVarName(typeName, usecaseSuffix string) string {
	if usecaseSuffix == "" || strings.Contains(strings.ToLower(typeName), strings.ToLower(usecaseSuffix)) {
		return "mock" + typeName
	}
	return "mock" + typeName + usecaseSuffix
}

// AppendModelVars builds deduplicated ModelVar entries using the method name suffix.
func AppendModelVars(
	existing []models.ModelVar,
	seen map[string]bool,
	rawModels map[string]string,
	sourceFile, methodName string,
) []models.ModelVar {
	suffix := ExtractMethodSuffix(methodName)
	for _, modelKey := range sortedModelKeys(rawModels) {
		part := strings.Split(modelKey, ".")
		if len(part) < 2 {
			continue
		}
		pkgName := part[0]
		typeName := part[1]
		varName := BuildMockVarName(typeName, suffix)
		if seen[varName] {
			continue
		}
		seen[varName] = true
		existing = append(existing, models.ModelVar{
			VarName:    varName,
			ModelKey:   modelKey,
			PkgName:    pkgName,
			TypeName:   typeName,
			SourceFile: sourceFile,
			MethodName: methodName,
		})
	}
	return existing
}

func sortModelVars(modelVars []models.ModelVar) []models.ModelVar {
	sorted := make([]models.ModelVar, len(modelVars))
	copy(sorted, modelVars)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].ModelKey != sorted[j].ModelKey {
			return sorted[i].ModelKey < sorted[j].ModelKey
		}
		return sorted[i].VarName < sorted[j].VarName
	})
	return sorted
}

func GenerateMockVars(modelVars []models.ModelVar) []jen.Code {
	var codes []jen.Code

	for _, mv := range sortModelVars(modelVars) {
		if mv.ImportPath != "" {
			codes = append(codes,
				jen.Id(mv.VarName).Qual(mv.ImportPath, mv.TypeName),
			)
		} else {
			codes = append(codes,
				jen.Id(mv.VarName).Id(mv.PkgName).Dot(mv.TypeName),
			)
		}
	}

	return codes
}

func GenerateInit(modelVars []models.ModelVar) []jen.Code {
	var body []jen.Code
	var methodOrder []string
	grouped := map[string][]models.ModelVar{}

	for _, mv := range modelVars {
		if _, exists := grouped[mv.MethodName]; !exists {
			methodOrder = append(methodOrder, mv.MethodName)
		}
		grouped[mv.MethodName] = append(grouped[mv.MethodName], mv)
	}

	for idx, methodName := range methodOrder {
		if idx > 0 {
			body = append(body, jen.Line())
		}
		if methodName != "" {
			body = append(body, jen.Comment(methodName))
		}
		for _, mv := range sortModelVars(grouped[methodName]) {
			if mv.ImportPath != "" {
				body = append(body,
					jen.Id(mv.VarName).Op("=").Qual(mv.ImportPath, mv.TypeName).Op("{}"),
				)
			} else {
				body = append(body,
					jen.Id(mv.VarName).Op("=").Id(mv.PkgName).Dot(mv.TypeName).Op("{}"),
				)
			}
		}
	}

	return body
}

// GetFilePaths parses -package, -filename, -mocks, and -scan-mocks and returns full usecase file paths.
func GetFilePaths() []string {
	var filenames multiStringFlag
	var mockInputs multiStringFlag
	flag.Var(&filenames, "filename", "name(s) of usecase file(s), comma-separated or repeated")
	flag.StringVar(&Package, "package", "", "package directory of the usecase file(s)")
	flag.Var(&mockInputs, "mocks", "manual mock file/dir or Interface=path mapping (comma-separated or repeated)")
	flag.BoolVar(&ScanMocks, "scan-mocks", true, "auto-scan directories named mocks under module root")
	flag.Parse()

	if len(filenames) == 0 {
		log.Fatal("flag filename not found")
	}
	if Package == "" {
		log.Fatal("flag package not found")
	}

	FileNames = filenames
	FileName = filenames[0]
	MockInputs = mockInputs

	paths := make([]string, 0, len(filenames))
	for _, name := range filenames {
		paths = append(paths, filepath.Join(Package, name))
	}
	return paths
}

func GetFilePath() string {
	paths := GetFilePaths()
	return paths[0]
}
func GenerateTx(tx *gorm.DB) (*gorm.DB, sqlmock.Sqlmock) {
	if constants.MODE == constants.MODE_UNIT_TEST {
		return MockDBConn(tx)
	}
	return tx, nil
}

func MockDBConn(db *gorm.DB) (*gorm.DB, sqlmock.Sqlmock) {
	if db != nil {
		return db, nil
	}

	sqlDb, mockCfg, err := sqlmock.New()
	if err != nil {
		log.Fatalf("an error '%s' was not expected when opening a stub database connection", err)
	}

	dialector := postgres.New(postgres.Config{
		DSN:                  "sqlmock_db_0",
		DriverName:           "postgres",
		Conn:                 sqlDb,
		PreferSimpleProtocol: true,
	})

	gormDb, err := gorm.Open(dialector)
	if err != nil {
		log.Fatal("connection error")
		return nil, nil
	}

	return gormDb, mockCfg
}

func NormalizeStructName(raw string) string {
	if strings.Contains(raw, "Usecase") {
		return strings.ReplaceAll(raw, "Usecase", "TestRepo")
	}
	if !strings.Contains(raw, "TestRepo") {
		return raw + "TestRepo"
	}
	return raw
}

func CollectOutputFiles(
	usecaseFile *jen.File,
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	cfg models.GenConfig,
) []*jen.File {
	files := make([]*jen.File, 0, 1+len(methodFileOrder))
	files = append(files, usecaseFile)
	for _, outName := range methodFileOrder {
		files = append(files, methodTestFiles[outName])
	}
	for _, f := range files {
		f.ImportName(cfg.UsecaseImportPath, cfg.UsecasePkg)
	}
	return files
}

func AppendTestHelpers(usecaseFile *jen.File) {
	usecaseFile.Func().
		Id("RunTest").
		Params(
			jen.Id("t").Op("*").Qual("testing", "T"),
			jen.Id("name").String(),
			jen.Id("fn").Func().Params(jen.Id("t").Op("*").Qual("testing", "T")),
		).
		Block(
			jen.Id("t").Dot("Helper").Params().Line(),
			jen.If(jen.Op("!").Id("t").Dot("Run").Params(jen.Id("name"), jen.Id("fn"))).Block(
				jen.Id("t").Dot("FailNow").Params(),
			),
		)
}

// GenerateTestHelperFile generates tests/helper/helper.go directly with MockDBConn.
func GenerateTestHelperFile() error {
	dstDir := filepath.Join("tests", "helper")
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return fmt.Errorf("create %s: %w", dstDir, err)
	}

	sqlmockPkg := "github.com/DATA-DOG/go-sqlmock"
	postgresPkg := "gorm.io/driver/postgres"
	gormPkg := "gorm.io/gorm"

	f := jen.NewFile("testhelper")
	f.ImportName(sqlmockPkg, "sqlmock")
	f.ImportName(postgresPkg, "postgres")
	f.ImportName(gormPkg, "gorm")

	f.Func().
		Id("MockDBConn").
		Params(
			jen.Id("db").Op("*").Qual(gormPkg, "DB"),
			jen.Id("isCommit"),
			jen.Id("isRollback").Bool(),
		).
		Params(
			jen.Op("*").Qual(gormPkg, "DB"),
			jen.Qual(sqlmockPkg, "Sqlmock"),
		).
		Block(
			jen.If(jen.Id("db").Op("!=").Nil()).Block(
				jen.Return(jen.Id("db"), jen.Nil()),
			).Line(),
			jen.List(jen.Id("sqlDb"), jen.Id("mockCfg"), jen.Id("err")).Op(":=").Qual(sqlmockPkg, "New").Params(),
			jen.If(jen.Id("err").Op("!=").Nil()).Block(
				jen.Qual("log", "Fatalf").Params(jen.Lit("an error '%s' was not expected when opening a stub database connection"), jen.Id("err")),
			).Line(),
			jen.If(jen.Id("isCommit")).Block(
				jen.Id("mockCfg").Dot("ExpectBegin").Params(),
				jen.Id("mockCfg").Dot("ExpectCommit").Params(),
			).Else().If(jen.Id("isRollback")).Block(
				jen.Id("mockCfg").Dot("ExpectBegin").Params(),
				jen.Id("mockCfg").Dot("ExpectRollback").Params(),
			).Line(),
			jen.Id("dialector").Op(":=").Qual(postgresPkg, "New").Params(
				jen.Qual(postgresPkg, "Config").Values(jen.Dict{
					jen.Id("DSN"):                  jen.Lit("sqlmock_db_0"),
					jen.Id("DriverName"):           jen.Lit("postgres"),
					jen.Id("Conn"):                 jen.Id("sqlDb"),
					jen.Id("PreferSimpleProtocol"): jen.True(),
				}),
			).Line(),
			jen.List(jen.Id("gormDb"), jen.Id("err")).Op(":=").Qual(gormPkg, "Open").Params(jen.Id("dialector")),
			jen.If(jen.Id("err").Op("!=").Nil()).Block(
				jen.Qual("log", "Fatal").Params(jen.Lit("connection error")),
				jen.Return(jen.Nil(), jen.Nil()),
			).Line(),
			jen.Return(jen.Id("gormDb"), jen.Id("mockCfg")),
		)

	return f.Save(filepath.Join(dstDir, "helper.go"))
}

func WriteMethodTestFiles(
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
	InitFuncName string,
	modelVars []models.ModelVar,
) error {
	for i, outName := range methodFileOrder {
		tf := methodTestFiles[outName]
		tf.Add(methodFuncsByOut[outName]...)
		if i == 0 {
			tf.Func().
				Id(InitFuncName).
				Params().
				Block(GenerateInit(modelVars)...).
				Line()
		}
		if err := tf.Save(filepath.Join("tests", outName)); err != nil {
			return fmt.Errorf("error saving %s: %w", outName, err)
		}
	}
	return nil
}

func ExtractSelector(expr ast.Expr) (string, string, bool) {
	isPtr := false
	if star, ok := expr.(*ast.StarExpr); ok {
		isPtr = true
		expr = star.X
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			return pkgIdent.Name, sel.Sel.Name, isPtr
		}
	}
	return "", "", isPtr
}

func MatchConstructorParams(
	cons *ast.FuncDecl,
	paramExprByType map[string][]jen.Code,
	fallback []jen.Code,
) []jen.Code {
	if cons == nil || cons.Type == nil || cons.Type.Params == nil || len(cons.Type.Params.List) == 0 {
		return fallback
	}

	usedIdx := map[string]int{}
	var params []jen.Code
	for _, p := range cons.Type.Params.List {
		pkgAlias, typeName, _ := ExtractSelector(p.Type)
		if typeName == "" {
			return fallback
		}
		typeKey := pkgAlias + "." + typeName
		candidates := paramExprByType[typeKey]
		count := len(p.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			idx := usedIdx[typeKey]
			if idx >= len(candidates) {
				return fallback
			}
			params = append(params, candidates[idx])
			usedIdx[typeKey] = idx + 1
		}
	}
	return params
}

func PickDefaultMethodFile(FilePaths []string) string {
	for _, fp := range FilePaths {
		if strings.TrimSuffix(filepath.Base(fp), ".go") != "usecase" {
			return fp
		}
	}
	return FilePaths[0]
}

func OutputTestFileName(sourcePath, UsecasePkg string) string {
	base := strings.TrimSuffix(filepath.Base(sourcePath), ".go")
	if base == "usecase" || base == "main" {
		pkgPrefix := strings.ToLower(UsecasePkg)
		if pkgPrefix == "" {
			pkgPrefix = "generated"
		}
		base = pkgPrefix + "_" + base
	}
	return base + "_test.go"
}
