# 🤝 Contributing to VRIN

First off, thank you for considering contributing to VRIN! We welcome all kinds of contributions — from bug reports and documentation to new features.

## 📋 Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Development Workflow](#development-workflow)
- [Coding Standards](#coding-standards)
- [Testing Guidelines](#testing-guidelines)
- [Pull Request Process](#pull-request-process)
- [Project Structure](#project-structure)

## Code of Conduct

This project and everyone participating in it is governed by our [Code of Conduct](CODE_OF_CONDUCT.md). By participating, you are expected to uphold this code.

## Getting Started

### Prerequisites

- **Go 1.25+** — [Install Go](https://go.dev/doc/install)
- **Git** — [Install Git](https://git-scm.com/downloads)
- **GNU Make** — For using the `Makefile`
- **(Optional) golangci-lint** — `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest`

### Fork & Clone

```bash
# Fork the repository on GitHub, then:
git clone https://github.com/YOUR_USERNAME/virtualRandomIpNetwork.git
cd virtualRandomIpNetwork
git remote add upstream https://github.com/Ir35e7I/virtualRandomIpNetwork.git
```

### Verify Setup

```bash
make build       # Build the binary
make test        # Run tests (all should pass)
./build/vrin --help  # CLI should work
```

## Development Workflow

### 1. Create a Branch

```bash
git checkout -b feature/your-feature-name
# or
git checkout -b fix/your-bug-fix
```

### 2. Make Your Changes

Follow the [coding standards](#coding-standards) and [testing guidelines](#testing-guidelines) below.

### 3. Run Checks Locally

```bash
make test-race   # Tests with race detector
make vet         # Static analysis (alias: go vet ./...)
make lint        # golangci-lint (if installed)
go fmt ./...     # Format code
```

### 4. Commit Your Changes

We follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add new command for XYZ
fix: correct DHCP lease renewal logic
docs: update README with new examples
test: add integration tests for VPN rotation
refactor: simplify App.Start() error handling
ci: update GoReleaser config for Windows ARM
deps: bump cobra to v1.10.2
```

### 5. Push and Create a PR

```bash
git push origin feature/your-feature-name
```

Then open a Pull Request against the `main` branch (see [PR Process](#pull-request-process)).

## Coding Standards

### General

- **Idiomatic Go**: Follow [Effective Go](https://go.dev/doc/effective_go) and [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- **gofmt**: All code must be formatted with `go fmt` (enforced in CI)
- **No global state**: Use the `App` struct pattern with dependency injection (see `cmd/root.go`)
- **No panics**: Return errors instead
- **Context**: Use `context.Context` for cancellation and timeouts

### Naming

| Pattern | Example | Notes |
|---|---|---|
| Packages | `config`, `network`, `vpn` | Lowercase, no underscores |
| Interfaces | `TUNInterface`, `VPNClient`, `Rotator` | Descriptive nouns |
| Exported types | `Config`, `DHCPServer` | PascalCase |
| Unexported | `cfgFile`, `runStatus()` | camelCase |
| Constants | `DefaultConfigFile` | PascalCase with Default prefix |
| Tests | `TestFuncName_Scenario` | PascalCase with underscores |

### Error Handling

- Always wrap errors with context: `fmt.Errorf("doing XYZ: %w", err)`
- Use `slog` for structured logging (not `log` or `fmt.Print`)
- Prefer typed errors over string errors
- Clean up resources on error paths (see `App.Stop()` for the pattern)

### Imports

Order imports in three groups (separated by blank line):

```go
import (
    // Standard library
    "fmt"
    "net"
    
    // Third-party
    "github.com/spf13/cobra"
    "gopkg.in/yaml.v3"
    
    // Internal
    "github.com/r35e7/virtualRandomIpNetwork/internal/config"
)
```

## Testing Guidelines

### Test Coverage Goals

| Package | Current | Target |
|---|---|---|
| `config` | ~80% | ≥85% |
| `network` | ~70% | ≥80% |
| `vpn` | ~75% | ≥80% |
| `health` | ~85% | ≥90% |
| `cmd` | ~80% | ≥85% |

### Writing Tests

- Use `testing.T` (no third-party test frameworks)
- Use `t.TempDir()` for temporary files
- Use table-driven tests with `[]struct{...}`
- Use `httptest.NewServer` for HTTP tests
- Use mocks from `cmd/cmd_integration_test.go` for App tests

### Running Tests

```bash
make test          # All tests
make test-v        # Verbose
make test-race     # With race detector
make test-coverage # Coverage report

# Specific package
go test -v -count=1 ./internal/network/...

# Specific test
go test -v -run TestDHCPLeaseManagement ./internal/network/
```

### Benchmark Tests

```bash
go test -bench=. -benchmem ./...
```

## Pull Request Process

1. **Ensure all CI checks pass** — tests, lint, build, security
2. **Update documentation** — README, TESTING.md, or inline code docs
3. **Add or update tests** — new features should include tests
4. **Keep PRs focused** — one feature/fix per PR (avoid mega-PRs)
5. **Write a clear description** — what, why, and how you tested
6. **Review your own PR first** — use the PR template checklist
7. **Address feedback** — respond to review comments promptly

### PR Review Checklist

- [ ] Does the code compile? (`make build`)
- [ ] Do all tests pass? (`make test-race`)
- [ ] Are there no linter warnings? (`make lint`)
- [ ] Is the code idiomatic Go?
- [ ] Are errors handled properly?
- [ ] Are there tests for new functionality?
- [ ] Is documentation updated?

## Project Structure

```
.
├── cmd/                  # CLI commands (Cobra)
│   ├── vrin/             # Entry point
│   ├── root.go           # Commands + App struct
│   ├── interfaces.go     # Interfaces for DI
│   └── *_test.go         # Tests + mocks
├── internal/
│   ├── config/           # YAML config management
│   ├── network/          # TUN, DHCP, NAT/routing
│   ├── vpn/              # ProtonVPN wrapper, rotation
│   └── health/           # Public IP checker
├── scripts/              # Shell scripts
├── docs/                 # Documentation
├── .github/              # CI/CD, issue templates
└── Dockerfile            # Container build
```

## Need Help?

- Open a [Discussion](https://github.com/Ir35e7I/virtualRandomIpNetwork/discussions)
- Check the [docs/](docs/) directory
- Read the [TESTING.md](docs/TESTING.md) guide

---

> 💡 **Tip**: Run `make help` to see all available Make targets.

Thank you for contributing! 🚀
