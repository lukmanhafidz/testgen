package helper

import (
	"flag"
	"fmt"
	"go/ast"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/models"
)

var (
	FileName   = ""
	FileNames  []string
	Package    = ""
	MockInputs []string
	ScanMocks  = true
	GenBody    = true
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

// LocalDirForImport maps a module-local import path to its filesystem directory under rootDir.
func LocalDirForImport(rootDir, mainPkg, importPath string) (string, bool) {
	if mainPkg == "" || !strings.HasPrefix(importPath, mainPkg+"/") {
		return "", false
	}

	rel := strings.TrimPrefix(importPath, mainPkg+"/")
	return filepath.Join(rootDir, filepath.FromSlash(rel)), true
}

func extractTitleWords(name string, suffixes []string, trimDigits bool, maxWords int) []string {
	trimmed := name
	if trimDigits {
		trimmed = strings.TrimRight(trimmed, "0123456789")
	}

	for _, suffix := range suffixes {
		if strings.HasSuffix(trimmed, suffix) {
			trimmed = strings.TrimSuffix(trimmed, suffix)
			break
		}
	}

	words := SplitIdentifierWords(trimmed)
	if len(words) == 0 {
		return nil
	}

	if maxWords > 0 && len(words) > maxWords {
		words = words[:maxWords]
	}

	for i, w := range words {
		runes := []rune(w)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}

	return words
}

// FormatSuccessTestName builds a human-readable "Success <Words>" subtest name from a method name.
func FormatSuccessTestName(methodName string) string {
	words := extractTitleWords(methodName, []string{"Usecase", "UseCase", "usecase"}, false, 0)
	if len(words) == 0 {
		return "Success"
	}

	return "Success " + strings.Join(words, " ")
}

// UpperFirst returns s with its first Unicode rune uppercased.
func UpperFirst(s string) string {
	if s == "" {
		return ""
	}

	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// LowerFirst returns s with its first Unicode rune lowercased.
func LowerFirst(s string) string {
	if s == "" {
		return ""
	}

	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}

// FixtureTypeName returns the per-method fixture struct name.
func FixtureTypeName(methodName string) string {
	if methodName == "" {
		return "methodFixture"
	}

	return LowerFirst(methodName) + "Fixture"
}

// FixtureFuncName returns the per-method fixture factory function name.
func FixtureFuncName(methodName string) string {
	if methodName == "" {
		return "newMethodFixture"
	}

	return "new" + UpperFirst(methodName) + "Fixture"
}

// SplitIdentifierWords splits a CamelCase or delimited identifier into individual word tokens.
func SplitIdentifierWords(s string) []string {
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

// AppendModelVars builds per-method deduplicated ModelVar entries.
func AppendModelVars(
	existing []models.ModelVar,
	seen map[string]bool,
	rawModels map[string]string,
	sourceFile, methodName string,
) []models.ModelVar {
	for _, modelKey := range sortedModelKeys(rawModels) {
		part := strings.Split(modelKey, ".")
		if len(part) < 2 {
			continue
		}

		key := methodName + "|" + modelKey
		if seen[key] {
			continue
		}

		seen[key] = true
		pkgName := part[0]
		typeName := part[1]
		existing = append(existing, models.ModelVar{
			VarName:    LowerFirst(typeName),
			ModelKey:   modelKey,
			PkgName:    pkgName,
			TypeName:   typeName,
			SourceFile: sourceFile,
			MethodName: methodName,
		})
	}

	return existing
}

// AssignFixtureFieldNames assigns unique, Go-valid struct field names per method for modelVars.
func AssignFixtureFieldNames(modelVars []models.ModelVar) {
	grouped := map[string][]int{}
	var methodOrder []string
	for i, mv := range modelVars {
		if _, exists := grouped[mv.MethodName]; !exists {
			methodOrder = append(methodOrder, mv.MethodName)
		}

		grouped[mv.MethodName] = append(grouped[mv.MethodName], i)
	}

	for _, methodName := range methodOrder {
		indices := grouped[methodName]
		sort.Slice(indices, func(a, b int) bool {
			ma, mb := modelVars[indices[a]], modelVars[indices[b]]
			if ma.ModelKey != mb.ModelKey {
				return ma.ModelKey < mb.ModelKey
			}

			return ma.TypeName < mb.TypeName
		})

		used := map[string]bool{}
		for _, idx := range indices {
			mv := modelVars[idx]
			candidate := LowerFirst(mv.TypeName)
			if candidate == "" || token.Lookup(candidate) != token.IDENT || used[candidate] {
				prefix := LowerFirst(mv.PkgName)
				if prefix == "" {
					prefix = "val"
				}

				candidate = prefix + UpperFirst(mv.TypeName)
			}

			if token.Lookup(candidate) != token.IDENT || used[candidate] {
				base := candidate
				for n := 2; ; n++ {
					next := fmt.Sprintf("%s%d", base, n)
					if !used[next] {
						candidate = next
						break
					}
				}
			}

			used[candidate] = true
			modelVars[idx].VarName = candidate
		}
	}
}

// ModelVarsForMethod returns sorted ModelVar entries belonging to methodName.
func ModelVarsForMethod(modelVars []models.ModelVar, methodName string) []models.ModelVar {
	var out []models.ModelVar
	for _, mv := range modelVars {
		if mv.MethodName == methodName {
			out = append(out, mv)
		}
	}

	return sortModelVars(out)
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

func modelTypeExpr(mv models.ModelVar) jen.Code {
	if mv.ImportPath != "" {
		return jen.Qual(mv.ImportPath, mv.TypeName)
	}

	return jen.Id(mv.PkgName).Dot(mv.TypeName)
}

// BuildFixtureDecls builds the per-method fixture struct and factory function declarations.
func BuildFixtureDecls(methodName string, modelVars []models.ModelVar, targetFile *jen.File) []jen.Code {
	vars := ModelVarsForMethod(modelVars, methodName)
	if len(vars) == 0 {
		return nil
	}

	if targetFile != nil {
		RegisterModelImports(vars, targetFile)
	}

	structFields := make([]jen.Code, 0, len(vars))
	initDict := jen.Dict{}
	for _, mv := range vars {
		structFields = append(structFields, jen.Id(mv.VarName).Add(modelTypeExpr(mv)))
		initDict[jen.Id(mv.VarName)] = jen.Add(modelTypeExpr(mv)).Op("{}")
	}

	fixtureType := FixtureTypeName(methodName)
	fixtureFunc := FixtureFuncName(methodName)
	return []jen.Code{
		jen.Commentf("%s holds test data for %s.", fixtureType, methodName).
			Line().
			Type().Id(fixtureType).Struct(structFields...).
			Line(),
		jen.Commentf("%s returns default test data for %s.", fixtureFunc, methodName).
			Line().
			Func().Id(fixtureFunc).Params().Id(fixtureType).Block(
			jen.Return(jen.Id(fixtureType).Values(initDict)),
		).
			Line(),
	}
}

// ListNonTestGoFiles returns sorted paths of non-test .go files directly inside dir.
func ListNonTestGoFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		paths = append(paths, filepath.Join(dir, name))
	}

	sort.Strings(paths)
	return paths, nil
}

// GetFilePaths parses -package, -filename, -mocks, -scan-mocks, and -gen-body and returns full usecase file paths.
func GetFilePaths() []string {
	var filenames multiStringFlag
	var mockInputs multiStringFlag
	flag.Var(&filenames, "filename", "optional name(s) of usecase file(s), comma-separated or repeated (defaults to all non-test .go files in -package)")
	flag.StringVar(&Package, "package", "", "package directory of the usecase file(s)")
	flag.Var(&mockInputs, "mocks", "manual mock file/dir or Interface=path mapping (comma-separated or repeated)")
	flag.BoolVar(&ScanMocks, "scan-mocks", true, "auto-scan directories named mocks under module root")
	flag.BoolVar(&GenBody, "gen-body", true, "generate RunTest success body with mock expectations")
	flag.Parse()

	if Package == "" {
		log.Fatal("flag package not found")
	}

	var paths []string
	if len(filenames) > 0 {
		paths = make([]string, 0, len(filenames))
		for _, name := range filenames {
			paths = append(paths, filepath.Join(Package, name))
		}

		FileNames = filenames
	} else {
		discovered, err := ListNonTestGoFiles(Package)
		if err != nil {
			log.Fatalf("error scanning package %s: %v", Package, err)
		}

		if len(discovered) == 0 {
			log.Fatalf("no non-test .go files found in package %s", Package)
		}

		paths = discovered
		FileNames = make([]string, 0, len(discovered))
		for _, p := range discovered {
			FileNames = append(FileNames, filepath.Base(p))
		}
	}

	FileName = FileNames[0]
	MockInputs = mockInputs
	return paths
}

// NormalizeTestMocksName converts a usecase struct name into its unexported *TestMocks equivalent.
func NormalizeTestMocksName(raw string) string {
	name := raw
	switch {
	case strings.Contains(name, "Usecase"):
		name = strings.ReplaceAll(name, "Usecase", "TestMocks")
	case strings.Contains(name, "UseCase"):
		name = strings.ReplaceAll(name, "UseCase", "TestMocks")
	case !strings.Contains(name, "TestMocks"):
		name += "TestMocks"
	}

	return LowerFirst(name)
}

// TrimConstructorPrefix strips leading New, Initialize, or Init prefixes from a constructor name.
func TrimConstructorPrefix(name string) string {
	switch {
	case strings.HasPrefix(name, "New"):
		return strings.TrimPrefix(name, "New")
	case strings.HasPrefix(name, "Initialize"):
		return strings.TrimPrefix(name, "Initialize")
	case strings.HasPrefix(name, "Init"):
		return strings.TrimPrefix(name, "Init")
	default:
		return name
	}
}

// BuildTestSetupFuncName builds the test setup helper function name from a usecase constructor name.
func BuildTestSetupFuncName(consName string) string {
	base := TrimConstructorPrefix(consName)
	if base == "" {
		base = "Usecase"
	}

	return "new" + UpperFirst(base) + "TestSetup"
}

// RegisterModelImports registers resolved import paths and aliases for modelVars on files.
func RegisterModelImports(modelVars []models.ModelVar, files ...*jen.File) {
	for _, mv := range modelVars {
		if mv.ImportPath == "" {
			continue
		}

		for _, f := range files {
			if mv.ImportAlias != "" {
				f.ImportAlias(mv.ImportPath, mv.ImportAlias)
			} else {
				f.ImportName(mv.ImportPath, mv.PkgName)
			}
		}
	}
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
	usecaseFile.Comment("RunTest executes a subtest and stops the parent test immediately on failure.")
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
		).
		Line()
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

	f.Comment("MockDBConn creates a GORM DB backed by sqlmock with optional transaction expectations.")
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
		).
		Line()

	return f.Save(filepath.Join(dstDir, "helper.go"))
}

func WriteMethodTestFiles(
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
) error {
	for _, outName := range methodFileOrder {
		tf := methodTestFiles[outName]
		for _, fn := range methodFuncsByOut[outName] {
			tf.Add(fn)
		}

		if err := tf.Save(filepath.Join("tests", outName)); err != nil {
			return fmt.Errorf("error saving %s: %w", outName, err)
		}
	}

	return nil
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
