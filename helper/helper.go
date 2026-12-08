package helper

import (
	"flag"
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
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	FileName = ""
	Package  = ""
)

func ReadExprType(expr ast.Expr, result map[string]string) {

	switch t := expr.(type) {

	case *ast.SelectorExpr:
		// model.User
		if pkg, ok := t.X.(*ast.Ident); ok {
			result[pkg.Name+"."+t.Sel.Name] = "struct"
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
		pkg := models[full]
		part := strings.Split(full, ".")
		if len(part) < 2 {
			continue
		}
		name := part[1]

		varName := "mock" + name

		body = append(body,
			jen.Id(varName).Op("=").Qual(pkg, name).Op("{}"),
		)
	}

	return body
}

func GetFilePath() string {
	flag.StringVar(&FileName, "filename", "", "name of a usecase file")
	flag.StringVar(&Package, "package", "", "package of a usecase file")
	flag.Parse()

	if FileName == "" {
		log.Fatal("flag filename not found")
	}
	if Package == "" {
		log.Fatal("flag package not found")
	}

	return filepath.Join(Package, FileName)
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
