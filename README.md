# testgen

`testgen` is a Go CLI tool that parses usecase source files using `go/ast` and generates unit test scaffolding with [`github.com/dave/jennifer`](https://github.com/dave/jennifer). It inspects your usecase struct, interface, constructor, and methods to generate mock repository wiring, GORM/`go-sqlmock` database helpers, pre-declared model/DTO mock variables, and per-file method test stubs.

## Features

- **AST-Based Code Inspection**: Parses usecase structs, interfaces, constructors (`New*`, `Initialize*`, `Init*`, or functions returning the target interface/struct), and receiver methods via `go/ast`.
- **Single & Multi-File Usecases**: Supports a single file or multiple files (via comma-separated or repeated `-filename` flags), splitting generated method tests to mirror each source file.
- **Automatic Mock Wiring**:
  - Struct dependencies whose type name starts with `I` (e.g., `repository.IOrderRepo`) are wired to `*mocks.<TypeName>` from `<module>/mocks`.
  - `*gorm.DB` dependencies are automatically detected and initialized with a generated `testhelper.MockDBConn` helper backed by `go-sqlmock` and GORM's Postgres dialector (and sets `constants.MODE = constants.MODE_UNIT_TEST` when a `constant`/`constants` package is imported).
  - Non-interface dependencies retain their resolved types.
- **Smart Model & DTO Extraction**: Scans interface signatures, method parameters/returns (including Go generic types), composite literals, `var` declarations, and `new(...)` expressions to generate global `mock*` model variables and an initialization function—while automatically filtering out Go standard library packages, common third-party libraries, and non-model packages (`constants`, `common`, `repository`, `mocks`, `helper`).
- **Clean Scaffolding Output**: Generates `tests/usecase_test.go`, per-file `tests/<name>_test.go` files, and `tests/helper/helper.go`.

## Prerequisites

- **Go 1.25+**
- Run `testgen` from the **root directory of your Go module** (where `go.mod` resides).
- If your usecase depends on `I`-prefixed interfaces, mock implementations are expected under `<module>/mocks` (e.g., generated with `mockgen` or `mockery`).
- Your target project should include the dependencies used by the generated tests when running `go test`:
  - `github.com/stretchr/testify/assert`
  - `github.com/DATA-DOG/go-sqlmock` (when using `*gorm.DB`)
  - `gorm.io/gorm` and `gorm.io/driver/postgres` (when using `*gorm.DB`)

## Installation

### Install via `go install`

```bash
go install github.com/lukmanhafidz/testgen@latest
```

### Build from Source

```bash
git clone https://github.com/lukmanhafidz/testgen.git
cd testgen
go build -o testgen .
```

Or run directly without building a binary:

```bash
go run . -package=<dir> -filename=<file.go>
```

## Usage

Run `testgen` from the root of the target Go module:

```bash
testgen -package=<package-dir> -filename=<file1.go[,file2.go]>
```

### CLI Flags

| Flag | Required | Description |
| :--- | :--- | :--- |
| `-package` | Yes | Directory path of the usecase package relative to the module root (e.g., `usecase/` or `internal/order/usecase`). |
| `-filename` | Yes | Name(s) of the Go usecase file(s) inside `-package`. Supports comma-separated values or repeated flags. |

### Examples

**Single usecase file:**

```bash
testgen -package=internal/order/usecase -filename=order_usecase.go
```

**Multiple files in the same usecase package (comma-separated):**

```bash
testgen -package=internal/order/usecase -filename=usecase.go,create_order.go,get_order.go
```

**Multiple files using repeated `-filename` flags:**

```bash
testgen -package=internal/order/usecase -filename=usecase.go -filename=create_order.go
```

## Generated Output

Running `testgen` writes the generated scaffolding into `./tests`:

```text
tests/
├── helper/
│   └── helper.go             # MockDBConn helper (go-sqlmock + GORM Postgres dialector)
├── usecase_test.go           # Mock vars, test repo struct/constructor, Test* entrypoint, RunTest helper
└── <name>_test.go            # Per-file Test<Method> stubs and init*Data() function
```

> **Note:** If a source file is named `usecase.go`, its corresponding method test file is named `<package>_usecase_test.go` (e.g., `order_usecase_test.go` for `package order`).

### Example

Given a usecase file `internal/order/usecase.go`:

```go
package order

import (
	"github.com/example/app/model"
	"github.com/example/app/repository"
	"gorm.io/gorm"
)

type orderUsecase struct {
	db        *gorm.DB
	orderRepo repository.IOrderRepo
}

type IOrderUsecase interface {
	CreateOrder(req model.CreateOrderReq) (model.OrderResp, error)
}

func NewOrderUsecase(db *gorm.DB, orderRepo repository.IOrderRepo) IOrderUsecase {
	return &orderUsecase{
		db:        db,
		orderRepo: orderRepo,
	}
}

func (u *orderUsecase) CreateOrder(req model.CreateOrderReq) (model.OrderResp, error) {
	return model.OrderResp{}, nil
}
```

Running:

```bash
testgen -package=internal/order -filename=usecase.go
```

Generates:

**`tests/usecase_test.go`**:

```go
package tests

import (
	"testing"

	"github.com/example/app/internal/order"
	mocks "github.com/example/app/mocks"
	"github.com/example/app/model"
	testhelper "github.com/example/app/tests/helper"
	assert "github.com/stretchr/testify/assert"
)

var (
	mockCreateOrderReq       model.CreateOrderReq
	mockOrderRespCreateOrder model.OrderResp
)

type orderTestRepo struct {
	orderRepo *mocks.IOrderRepo
}

func NewOrderTestRepo() *orderTestRepo {
	orderRepo := new(mocks.IOrderRepo)

	return &orderTestRepo{orderRepo: orderRepo}
}

func TestOrderUsecase(t *testing.T) {
	db, _ := testhelper.MockDBConn(nil, false, false)
	orderTestRepoTest := NewOrderTestRepo()
	orderTestRepo := order.NewOrderUsecase(db, orderTestRepoTest.orderRepo)

	testCreateOrderResult := orderTestRepoTest.TestCreateOrder(t, orderTestRepo)
	assert.Equal(t, true, testCreateOrderResult)
}

func RunTest(t *testing.T, name string, fn func(t *testing.T)) {
	t.Helper()

	if !t.Run(name, fn) {
		t.FailNow()
	}
}
```

**`tests/order_usecase_test.go`**:

```go
package tests

import (
	"testing"

	"github.com/example/app/internal/order"
	"github.com/example/app/model"
)

func (r *orderTestRepo) TestCreateOrder(t *testing.T, usecase order.IOrderUsecase) bool {
	initNewOrderUsecaseData()
	result := true
	return result
}

func initNewOrderUsecaseData() {
	// CreateOrder
	mockCreateOrderReq = model.CreateOrderReq{}
	mockOrderRespCreateOrder = model.OrderResp{}
}
```

**`tests/helper/helper.go`**:

Contains `MockDBConn(db *gorm.DB, isCommit, isRollback bool) (*gorm.DB, sqlmock.Sqlmock)` configured with `gorm.io/driver/postgres` and `github.com/DATA-DOG/go-sqlmock` to stub transaction begin/commit/rollback expectations.

## Conventions & Rules

- **Naming Transformations**:
  - Struct & Constructor: `*Usecase` becomes `*TestRepo` (e.g., `approvalUsecase` -> `approvalTestRepo`, `NewApprovalUsecase` -> `NewApprovalTestRepo`). Names without `Usecase` get `TestRepo` appended.
  - Test entrypoint: `New*`, `Initialize*`, and `Init*` constructor prefixes are normalized to `Test*` (e.g., `NewApprovalUsecase` -> `TestApprovalUsecase`, `InitializeV1Usecase` -> `TestV1Usecase`).
  - Data initializer: `init<Constructor>Data()` (or `<constructor>Data()` if the constructor name already contains `init`), generated in the first method test file.
- **Interface & Database Detection**:
  - Any struct field whose type name begins with `I` is mapped to `*mocks.<TypeName>` under `<module>/mocks`.
  - Any struct field of type `*gorm.DB` (or `gorm.DB`) triggers `MockDBConn` injection in `tests/usecase_test.go`.
- **Excluded Packages**:
  - Standard library packages (`GOROOT/src`), common libraries (`gorm.io/`, `gofiber/`, `gin-gonic/`, `labstack/`, `stretchr/`, `go-sqlmock`, `logrus`, `zap`, `zerolog`, `uuid`, etc.), and non-model packages (`/constant`, `/constants`, `/common`, `/repository`, `/mocks`, `/helper`, `/helpers`) are excluded when collecting mock model variables.

## Project Structure

```text
.
├── main.go                  # CLI entrypoint, config loading, and usecase bundle scanning
├── constants/
│   └── constants.go         # Unit test mode constants
├── getters/
│   └── getters.go           # AST extractors for structs, interfaces, constructors, and model types
├── helper/
│   └── helper.go            # Flag parsing, library exclusions, mock var builders, and helper generation
├── models/
│   └── models.go            # Internal config, bundle, and repo metadata structures
├── parser/
│   ├── builder.go           # Test repo metadata and method test file builders
│   ├── parser.go            # AST parsing and import path resolution
│   └── writer.go            # Generates tests/usecase_test.go
└── test_helper/
    └── helper.go            # Reference MockDBConn helper implementation
```
