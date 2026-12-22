# testgen

`testgen` is a Go CLI tool that parses usecase source files using `go/ast` and generates unit test scaffolding with [`github.com/dave/jennifer`](https://github.com/dave/jennifer). It inspects your usecase struct, interface, constructor, and methods to generate mock repository wiring, GORM/`go-sqlmock` database helpers, pre-declared model/DTO mock variables, and per-file method test stubs.

## Features

- **AST-Based Code Inspection**: Parses usecase structs, interfaces, constructors (`New*`, `Initialize*`, `Init*`, or functions returning the target interface/struct), and receiver methods via `go/ast`.
- **Single & Multi-File Usecases**: Supports a single file or multiple files (via comma-separated or repeated `-filename` flags), splitting generated method tests to mirror each source file.
- **Automatic Mock & Dependency Wiring**:
  - Resolves constructor dependencies recursively—supporting both flat constructors (many leaf interfaces + `*gorm.DB`) and aggregated constructors (e.g., `repositories.Repository` or `hosts.Host` built by their own constructors).
  - Auto-scans `mocks/` directories across the module and supports manual `-mocks` file/directory or `InterfaceName=path` overrides, preferring mockery `New*(t)` constructors and falling back to `new(...)`.
  - Built-in providers handle `*gorm.DB` (via generated `testhelper.MockDBConn`, setting `constants.MODE = constants.MODE_UNIT_TEST` when a `constant`/`constants` package is imported), `zerolog.Logger` (`zerolog.Nop()`), `*slog.Logger` (`slog.Default()`), and `context.Context` (`context.Background()`), reusing shared instances across the dependency graph.
  - Non-interface/plain dependencies retain their resolved types as zero values.
- **Smart Model & DTO Extraction**: Scans interface signatures, method parameters/returns (including Go generic types), composite literals, `var` declarations, and `new(...)` expressions to generate global `mock*` model variables and an initialization function—while automatically filtering out Go standard library packages, common third-party libraries, and non-model packages (`constants`, `common`, `repository`, `mocks`, `helper`).
- **Clean Scaffolding Output**: Generates `tests/main_test.go`, per-file `tests/<name>_test.go` files, and `tests/helper/helper.go`.

## Prerequisites

- **Go 1.25+**
- Run `testgen` from the **root directory of your Go module** (where `go.mod` resides).
- If your usecase depends on interfaces, `testgen` auto-scans directories named `mocks` under the module root (or you can pass mock files/directories explicitly with `-mocks`).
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
testgen -package=<package-dir> [-filename=<file1.go[,file2.go]>]
```

### CLI Flags

| Flag | Required | Description |
| :--- | :--- | :--- |
| `-package` | Yes | Directory path of the usecase package relative to the module root (e.g., `usecase/` or `internal/order/usecase`). |
| `-filename` | No | Optional name(s) of the Go usecase file(s) inside `-package` (comma-separated or repeated). If omitted, scans all non-`*_test.go` `.go` files in `-package`. |
| `-mocks` | No | Manual mock file/directory or explicit `InterfaceName=path` mapping (comma-separated or repeated). Paths must be inside the module root. |
| `-scan-mocks` | No | Auto-scan directories named `mocks` under the module root (default: `true`). Set `-scan-mocks=false` to use only `-mocks` inputs. |
| `-gen-body` | No | Generate `RunTest` success-case bodies with `.On(..., mock.Anything).Return(...).Once()`, `.Run(...)` stubs for `Transaction` callbacks and read-prefix out-params, reusable origin-file `mock<Method>()` helpers for cross-calling usecase methods, and `AssertExpectations(t)` (default: `true`). Set `-gen-body=false` for empty stubs. |

### Examples

**Scan an entire usecase package (excludes `*_test.go`):**

```bash
testgen -package=internal/order/usecase
```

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

**Manual mock directory and explicit interface mapping:**

```bash
testgen -package=internal/order/usecase -filename=usecase.go -mocks=hosts/mars/mocks
testgen -package=internal/order/usecase -filename=usecase.go -mocks=HostMarsInterface=internal/fakes/mars.go
```

**Disable auto-scanning and use only manual mocks:**

```bash
testgen -package=internal/order/usecase -filename=usecase.go -scan-mocks=false -mocks=hosts/mars/mocks,repositories/order/mocks
```

## Generated Output

Running `testgen` writes the generated scaffolding into `./tests`:

```text
tests/
├── helper/
│   └── helper.go             # MockDBConn helper (go-sqlmock + GORM Postgres dialector)
├── main_test.go              # Mock vars, test repo struct/constructor, Test* entrypoint, RunTest helper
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

**`tests/main_test.go`**:

```go
package tests

import (
	"testing"

	"github.com/example/app/internal/order"
	mocks "github.com/example/app/mocks"
	"github.com/example/app/model"
	testhelper "github.com/example/app/tests/helper"
)

var (
	mockCreateOrderReq       model.CreateOrderReq
	mockOrderRespCreateOrder model.OrderResp
)

type orderTestRepo struct {
	orderRepo *mocks.IOrderRepo
}

func NewOrderTestRepo(t *testing.T) *orderTestRepo {
	orderRepo := mocks.NewIOrderRepo(t)

	return &orderTestRepo{orderRepo: orderRepo}
}

func TestOrderUsecase(t *testing.T) {
	db, _ := testhelper.MockDBConn(nil, false, false)
	orderTestRepoTest := NewOrderTestRepo(t)
	orderTestRepo := order.NewOrderUsecase(db, orderTestRepoTest.orderRepo)

	orderTestRepoTest.TestCreateOrder(t, orderTestRepo)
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

func (r *orderTestRepo) TestCreateOrder(t *testing.T, usecase order.IOrderUsecase) {
	initNewOrderUsecaseData()
	RunTest(t, "Success Create Order", func(t *testing.T) {

	})
}

func initNewOrderUsecaseData() {
	// CreateOrder
	mockCreateOrderReq = model.CreateOrderReq{}
	mockOrderRespCreateOrder = model.OrderResp{}
}
```

**`tests/helper/helper.go`**:

Contains `MockDBConn(db *gorm.DB, isCommit, isRollback bool) (*gorm.DB, sqlmock.Sqlmock)` configured with `gorm.io/driver/postgres` and `github.com/DATA-DOG/go-sqlmock` to stub transaction begin/commit/rollback expectations.

> **Note:** If a discovered mock exposes a mockery-style `New<MockType>(t)` constructor, the generated `New*TestRepo` / `Initialize*TestRepo` function automatically accepts `t *testing.T` and passes it through. Otherwise it falls back to `new(mocks.<MockType>)`.

## Dependency Resolution

`testgen` walks the usecase constructor's parameters recursively and classifies each dependency in this order:

1. **Built-in provider**: `*gorm.DB` (`testhelper.MockDBConn`), `zerolog.Logger` (`zerolog.Nop()`), `*slog.Logger` (`slog.Default()`), and `context.Context` (`context.Background()`).
2. **Explicit mock override**: A tier-0 mapping supplied via `-mocks=InterfaceName=path`.
3. **Manual interface mock**: A tier-1 mock supplied via `-mocks=path` (file or directory).
4. **Aggregate container interface**: A local interface with a constructor whose mocked parameters are sub-packages, manually specified via `-mocks`, or exposed via pure zero-arg getter methods. This keeps container interfaces like `repositories.Repository` expanded even when a tier-2 auto-scanned mock exists for the container itself.
5. **Auto-scanned interface mock**: A tier-2 mock discovered under a `mocks/` directory for interface types (and non-local types), so leaf interfaces with their own constructors are mocked instead of expanded.
6. **Local aggregate constructor**: Local package types with an exported constructor returning that type (preferring `New*`, `Initialize*`, or `Init*`), including structs and unmocked interfaces as a fallback (printing a `note:` to stderr). `testgen` recurses into the constructor's parameters; nested leaf mocks are declared as package-level `var`s in `tests/main_test.go` while `*TestRepo` keeps only the usecase's top-level fields.
7. **Missing mock / zero value**: Interfaces without mocks or constructors emit a `// TODO: no mock found ...` zero-value variable and stderr warning; plain structs, non-local types without mocks, or types hitting the cycle/depth guard use zero values.

Shared dependencies (such as a logger passed to the usecase, repository, and host constructors) are deduplicated and initialized once.

### Mock Lookup Ranking

When multiple mock structs match the same interface name, `testgen` selects the best candidate deterministically by:

1. **Tier**: Explicit `-mocks=InterfaceName=path` (0) < manual `-mocks=path` file/dir (1) < auto-scanned `mocks/` directories (2).
2. **Locality**: Mock inside the interface package's directory subtree < `<module>/mocks` < other packages.
3. **Import path / type name**: Lexicographical order as the final tie-breaker.

## Conventions & Rules

- **Naming Transformations**:
  - Struct & Constructor: `*Usecase` becomes `*TestRepo` (e.g., `approvalUsecase` -> `approvalTestRepo`, `NewApprovalUsecase` -> `NewApprovalTestRepo`). Names without `Usecase` get `TestRepo` appended.
  - Test entrypoint: `New*`, `Initialize*`, and `Init*` constructor prefixes are normalized to `Test*` (e.g., `NewApprovalUsecase` -> `TestApprovalUsecase`, `InitializeV1Usecase` -> `TestV1Usecase`).
  - Data initializer: `init<Constructor>Data()` (or `<constructor>Data()` if the constructor name already contains `init`), generated in the first method test file.
- **Database Detection**:
  - Top-level `*gorm.DB` parameters are initialized in `Test*` via `testhelper.MockDBConn(nil, false, false)`. Nested `*gorm.DB` parameters inside aggregate constructors are initialized inside `*TestRepo`.
- **Excluded Packages**:
  - Standard library packages (`GOROOT/src`), common libraries (`gorm.io/`, `gofiber/`, `gin-gonic/`, `labstack/`, `stretchr/`, `go-sqlmock`, `logrus`, `zap`, `zerolog`, `uuid`, etc.), and non-model packages (`/constant`, `/constants`, `/common`, `/repository`, `/mocks`, `/helper`, `/helpers`) are excluded when collecting mock model variables.

## Project Structure

```text
.
├── main.go                  # CLI entrypoint, config loading, and usecase bundle scanning
├── bodygen/
│   ├── bodygen.go           # AST-based success-case RunTest body generator
│   ├── bodygen_test.go      # Unit tests for body generation and 2-pass helpers
│   ├── plan.go              # Two-pass call graph analysis and origin-file mock helper emitter
│   └── values.go            # ModelVar matching, type formatting, and zero-value helpers
├── examples/
│   └── aggregate/           # Sample aggregated-constructor usecase fixture
├── getters/
│   └── getters.go           # AST extractors for structs, interfaces, constructors, and model types
├── helper/
│   └── helper.go            # Flag parsing, library exclusions, mock var builders, and helper generation
├── models/
│   └── models.go            # Internal config, bundle, and repo metadata structures
├── parser/
│   ├── builder.go           # Method test file builders
│   ├── builder_test.go      # Unit tests for method test generation and subtest naming
│   ├── parser.go            # AST parsing and import path resolution
│   └── writer.go            # Generates tests/main_test.go
└── resolver/
    ├── deps.go              # Recursive constructor dependency resolver
    ├── deps_test.go         # Unit tests for dependency resolution and metadata emission
    ├── emit.go              # Post-order RepoMetadata emitter and import aliasing
    ├── mockindex.go         # Manual and auto-scanned mock indexing and ranking
    ├── mockindex_test.go    # Unit tests for MockIndex behavior
    ├── pkgscan.go           # Cached local Go package AST loader
    └── providers.go         # Built-in provider expressions (*gorm.DB, zerolog, slog, context)
```
