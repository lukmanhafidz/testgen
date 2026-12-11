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

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/dave/jennifer/jen"
	"github.com/lukmanhafidz/testgen/constants"
	"github.com/lukmanhafidz/testgen/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	FileName  = ""
	FileNames []string
	Package   = ""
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

func GenerateMockVars(models map[string]string) []jen.Code {
	var codes []jen.Code

	for _, full := range sortedModelKeys(models) {
		importPath := models[full]
		part := strings.Split(full, ".")
		if len(part) < 2 {
			continue
		}
		pkg := part[0]
		name := part[1]

		varName := "mock" + name

		if importPath != "" {
			codes = append(codes,
				jen.Id(varName).Qual(importPath, name),
			)
		} else {
			codes = append(codes,
				jen.Id(varName).Id(pkg).Dot(name),
			)
		}
	}

	return codes
}

func GenerateInit(models map[string]string) []jen.Code {
	var body []jen.Code

	for _, full := range sortedModelKeys(models) {
		importPath := models[full]
		part := strings.Split(full, ".")
		if len(part) < 2 {
			continue
		}
		pkg := part[0]
		name := part[1]

		varName := "mock" + name

		if importPath != "" {
			body = append(body,
				jen.Id(varName).Op("=").Qual(importPath, name).Op("{}"),
			)
		} else {
			body = append(body,
				jen.Id(varName).Op("=").Id(pkg).Dot(name).Op("{}"),
			)
		}
	}

	return body
}

// GetFilePaths parses -package and -filename (supports comma-separated or repeated flags) and returns full file paths.
func GetFilePaths() []string {
	var filenames multiStringFlag
	flag.Var(&filenames, "filename", "name(s) of usecase file(s), comma-separated or repeated")
	flag.StringVar(&Package, "package", "", "package directory of the usecase file(s)")
	flag.Parse()

	if len(filenames) == 0 {
		log.Fatal("flag filename not found")
	}
	if Package == "" {
		log.Fatal("flag package not found")
	}

	FileNames = filenames
	FileName = filenames[0]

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

func AppendTestHelpers(usecaseFile *jen.File, HelperPath string) {
	usecaseFile.Func().
		Id("MockDBConn").
		Params(jen.Id("isCommit"), jen.Id("isRollback").Bool()).
		Op("*").Qual("gorm.io/gorm", "DB").
		Block(
			jen.List(jen.Id("db"), jen.Id("sqlMock")).Op(":=").Qual(HelperPath, "GenerateTx").Params(jen.Nil()).Line(),
			jen.If(jen.Id("isCommit")).Block(
				jen.Id("sqlMock").Dot("ExpectBegin").Params(),
				jen.Id("sqlMock").Dot("ExpectCommit").Params(),
			).Else().If(jen.Id("isRollback")).Block(
				jen.Id("sqlMock").Dot("ExpectBegin").Params(),
				jen.Id("sqlMock").Dot("ExpectRollback").Params(),
			).Line(),
			jen.Return(jen.Id("db")),
		).
		Line()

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

func WriteMethodTestFiles(
	methodFileOrder []string,
	methodTestFiles map[string]*jen.File,
	methodFuncsByOut map[string][]jen.Code,
	InitFuncName string,
	UsecaseModelMap map[string]string,
) error {
	for i, outName := range methodFileOrder {
		tf := methodTestFiles[outName]
		tf.Add(methodFuncsByOut[outName]...)
		if i == 0 {
			tf.Func().
				Id(InitFuncName).
				Params().
				Block(GenerateInit(UsecaseModelMap)...).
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
	if base == "usecase" {
		pkgPrefix := strings.ToLower(UsecasePkg)
		if pkgPrefix == "" {
			pkgPrefix = "generated"
		}
		base = pkgPrefix + "_usecase"
	}
	return base + "_test.go"
}

func MergeModelMap(dst, srcFiles, src map[string]string, sourceFile string) {
	for k, v := range src {
		if _, exists := dst[k]; !exists {
			dst[k] = v
			srcFiles[k] = sourceFile
		}
	}
}
