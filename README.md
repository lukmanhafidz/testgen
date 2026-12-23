# testgen

`testgen` is a Go command-line tool that reads your usecase code and generates unit test setup and starter tests for you (using [`jennifer`](https://github.com/dave/jennifer)). Instead of manually wiring mocks, setting up a fake GORM database, and writing boilerplate for every method, you run one command and get ready-to-edit test files.

## What It Does

- **Scans a folder or specific files**: Point it at your usecase package and it reads your struct, interface, constructor, and methods (automatically skipping `*_test.go` files).
- **Wires up mocks automatically**: Looks for mocks in your `mocks/` folders (or custom paths via `-mocks`). Works with both simple constructors and grouped constructors (such as a `Repository` or `Host` wrapper holding multiple sub-repositories).
- **Generates starter "happy path" tests**: By default (`-gen-body=true`), fills each `RunTest` block with `.On(..., mock.Anything).Return(...).Once()`, handles GORM transaction callbacks and pointer query parameters, reuses helper methods when one usecase method calls another, and appends `AssertExpectations(t)`. Use `-gen-body=false` if you prefer empty test stubs.
- **Handles common dependencies out of the box**: Automatically provides `*gorm.DB` (via a generated `go-sqlmock` helper), `zerolog.Logger`, `*slog.Logger`, and `context.Context`.
- **Creates per-method test data fixtures**: Collects the request/response models each method uses into a local `<method>Fixture` struct and `new<Method>Fixture()` function in that method's test file—no global model variables or shared `init*Data()` function.

> **P.S.** "Happy path" just means the normal success case—where everything goes right and nothing returns an error.

## Prerequisites

- **Go 1.25+**
- Run `testgen` from your **project root** (the folder containing `go.mod`).
- Packages your project needs to run the generated tests with `go test`:
  - `github.com/stretchr/testify` (`assert`, `require`, `mock`)
  - `gorm.io/gorm`, `gorm.io/driver/postgres`, and `github.com/DATA-DOG/go-sqlmock` (only needed if your usecase uses `*gorm.DB`)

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

You can also run it directly without installing a binary:

```bash
go run . -package=<dir>
```

## Quick Start

From your project root (where `go.mod` lives), run:

```bash
testgen -package=internal/order/usecase
```

Then run the generated tests:

```bash
go test ./tests/...
```

### Common Commands

**Generate tests for one file:**

```bash
testgen -package=internal/order/usecase -filename=order_usecase.go
```

**Generate tests for specific files (comma-separated or repeated flags):**

```bash
testgen -package=internal/order/usecase -filename=usecase.go,create_order.go,get_order.go
testgen -package=internal/order/usecase -filename=usecase.go -filename=create_order.go
```

**Point to a custom mock folder:**

```bash
testgen -package=internal/order/usecase -mocks=hosts/mars/mocks
```

**Map a specific interface to a specific mock file:**

```bash
testgen -package=internal/order/usecase -mocks=IOrderRepo=internal/fakes/order_mock.go
```

**Turn off auto-scanning and use only `-mocks`:**

```bash
testgen -package=internal/order/usecase -scan-mocks=false -mocks=hosts/mars/mocks,repositories/order/mocks
```

**Generate empty test functions without pre-filled mock calls:**

```bash
testgen -package=internal/order/usecase -gen-body=false
```

## CLI Flags

| Flag | Required | Default | What It Does |
| :--- | :--- | :--- | :--- |
| `-package` | Yes | `""` | Path to your usecase folder relative to the project root (e.g., `internal/order/usecase`). |
| `-filename` | No | all non-test `.go` files | Specific Go file(s) inside `-package`, comma-separated or repeated. Leave empty to scan the whole folder (skipping `*_test.go`). |
| `-mocks` | No | `""` | Custom mock file/folder or `InterfaceName=path` mapping (comma-separated or repeated). Paths must be inside your project root. |
| `-scan-mocks` | No | `true` | Automatically search folders named `mocks` inside your project. Set to `false` to use only `-mocks`. |
| `-gen-body` | No | `true` | Automatically fill `RunTest` blocks with starter success-case mock expectations and assertions. Set to `false` for empty test bodies. |

## Example: Before & After

Running `testgen` creates these files inside `./tests`:

```text
tests/
├── helper/
│   └── helper.go       # MockDBConn helper for mocking a GORM Postgres connection with go-sqlmock
├── main_test.go        # Mocks struct, new*TestSetup(t), Test* entrypoint, and RunTest helper
└── <name>_test.go      # One test file per usecase source file with per-method fixtures and Test<Method> functions
```

> **Note:** If a source file is named `usecase.go` or `main.go`, its test file is prefixed with the package name (for example, `order_usecase_test.go` for `package order`).

### Input: `internal/order/usecase.go`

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
	return u.orderRepo.Create(req)
}
```

### Command

```bash
testgen -package=internal/order
```

### Generated: `tests/main_test.go`

```go
package tests

import (
	"testing"

	"github.com/example/app/internal/order"
	mocks "github.com/example/app/mocks"
	testhelper "github.com/example/app/tests/helper"
)

// orderTestMocks holds mocked dependencies for IOrderUsecase.
type orderTestMocks struct {
	orderRepo *mocks.IOrderRepo
}

// newOrderUsecaseTestSetup initializes mocked dependencies and constructs a IOrderUsecase for testing.
func newOrderUsecaseTestSetup(t *testing.T) (order.IOrderUsecase, *orderTestMocks) {
	t.Helper()

	db, _ := testhelper.MockDBConn(nil, false, false)
	orderRepo := mocks.NewIOrderRepo(t)

	return order.NewOrderUsecase(db, orderRepo), &orderTestMocks{orderRepo: orderRepo}
}

// TestOrderUsecase runs unit tests for IOrderUsecase.
func TestOrderUsecase(t *testing.T) {
	uc, m := newOrderUsecaseTestSetup(t)

	m.TestCreateOrder(t, uc)
}

// RunTest executes a subtest and stops the parent test immediately on failure.
func RunTest(t *testing.T, name string, fn func(t *testing.T)) {
	t.Helper()

	if !t.Run(name, fn) {
		t.FailNow()
	}
}
```

### Generated: `tests/order_usecase_test.go`

```go
package tests

import (
	"testing"

	"github.com/example/app/internal/order"
	"github.com/example/app/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// createOrderFixture holds test data for CreateOrder.
type createOrderFixture struct {
	createOrderReq model.CreateOrderReq
	orderResp      model.OrderResp
}

// newCreateOrderFixture returns default test data for CreateOrder.
func newCreateOrderFixture() createOrderFixture {
	return createOrderFixture{
		createOrderReq: model.CreateOrderReq{},
		orderResp:      model.OrderResp{},
	}
}

// TestCreateOrder tests IOrderUsecase.CreateOrder.
func (r *orderTestMocks) TestCreateOrder(t *testing.T, usecase order.IOrderUsecase) {
	RunTest(t, "Success Create Order", func(t *testing.T) {
		f := newCreateOrderFixture()

		r.orderRepo.On("Create", mock.Anything).Return(f.orderResp, nil).Once()

		_, err := usecase.CreateOrder(f.createOrderReq)
		require.NoError(t, err)

		r.orderRepo.AssertExpectations(t)
	})
}
```

`testgen` also creates **`tests/helper/helper.go`**, which provides `MockDBConn(db *gorm.DB, isCommit, isRollback bool) (*gorm.DB, sqlmock.Sqlmock)` using `go-sqlmock` and GORM's Postgres dialector so you can stub database connections and transactions.

### What to Do Next

1. Fill in real sample values inside each method's `new<Method>Fixture()` (like `newCreateOrderFixture()`).
2. Replace `mock.Anything` with exact expected values anywhere you want stricter checks.
3. Add extra `RunTest` blocks for error cases and edge cases.
4. Run `go test ./tests/...`.

## How It Finds Mocks & Dependencies

When `testgen` looks at your constructor parameters, it wires each dependency in this simple order:

1. **Built-in helpers**: `*gorm.DB`, `zerolog.Logger`, `*slog.Logger`, and `context.Context` are wired automatically (and reused if multiple constructors need the same one).
2. **Manual `-mocks` inputs**: Exact `InterfaceName=path` overrides are checked first, then any mock files or folders you passed to `-mocks`.
3. **Auto-scanned `mocks/` folders**: Any folder named `mocks` in your project is scanned automatically; mocks closer to the interface's own folder are preferred.
4. **Nested constructors**: If your usecase takes a wrapper (like `repositories.Repository` or `hosts.Host`), `testgen` looks inside its constructor and wires up the mocks inside it too.
5. **Fallback**: If no mock is found for an interface, `testgen` leaves a `// TODO` comment and prints a warning in the terminal so you know what to fill in.

### Good to Know

- **Mock constructors**: Supports mockery-style `New<Mock>(t)` (automatically passes `t *testing.T`) and falls back to `new(mocks.<Mock>)`.
- **Naming pattern**: `*Usecase` becomes `*TestMocks` (e.g., `orderUsecase` → `orderTestMocks`), `New*`/`Initialize*`/`Init*` becomes `new<Name>TestSetup(t)` and `Test<Name>` (e.g., `NewOrderUsecase` → `newOrderUsecaseTestSetup(t)` and `TestOrderUsecase`), and each method's test data lives in `<method>Fixture` + `new<Method>Fixture()`.
- **Smart filtering**: Standard library packages, common frameworks (Fiber, Gin, Echo, GORM, loggers, etc.), and non-model folders (`constants`, `common`, `repository`, `mocks`, `helper`) are skipped when creating fixture fields.
- **Cross-calling methods**: If one usecase method calls another method on the same usecase, `testgen` generates a reusable `mock<Method>()` helper in that method's test file and reuses it. When the helper uses fixture data or has error-returning mock calls (or calls another helper that does), it also generates an optional `mock<Method>Opts` struct with `fixture` overrides and/or early-returning error injection.

## Project Structure

```text
.
├── main.go                 # Starts the CLI and runs the generation steps
├── bodygen/                # Builds starter RunTest bodies and reusable mock helpers
├── examples/
│   └── aggregate/          # Sample project showing grouped repository/host constructors
├── getters/                # Reads structs, interfaces, constructors, and model types from Go files
├── helper/                 # CLI flags, naming helpers, mock variable helpers, and helper.go writer
│   ├── helper.go
│   └── helper_test.go
├── models/                 # Shared data structures used across the generator
├── parser/                 # Parses Go files and writes main_test.go and <name>_test.go
└── resolver/               # Finds mocks and wires up constructor dependencies
```
