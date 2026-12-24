# Run `just` alone to list the recipes.

drawio := env("DRAWIO", if os() == "macos" { "/Applications/draw.io.app/Contents/MacOS/draw.io" } else { "drawio" })

# List the recipes.
default:
    @just --list

# Every check CI runs: formatting, vet, staticcheck, the tests with the race detector.
check: fmt-check lint test

# Run the tests with the race detector.
test:
    go test -race ./...

# Run the tests and say how much of the code they cover.
cover:
    go test -race -coverprofile=coverage.out ./...
    go tool cover -func=coverage.out | tail -1

# Format the code.
fmt:
    gofmt -w .

# Fail if any file is not formatted.
fmt-check:
    @test -z "$(gofmt -l .)" || (gofmt -l . && echo "run: just fmt" && exit 1)

# Vet the code and run staticcheck and govulncheck.
lint:
    go vet ./...
    go run honnef.co/go/tools/cmd/staticcheck@latest ./...
    go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Export the README's architecture images, light and dark, from docs/architecture.drawio (needs Draw.io).
diagram:
    "{{drawio}}" --export --format svg --embed-diagram --transparent --border 16 --embed-svg-fonts false --theme light --output docs/img/architecture-light.svg docs/architecture.drawio
    "{{drawio}}" --export --format svg --embed-diagram --transparent --border 16 --embed-svg-fonts false --theme dark --output docs/img/architecture-dark.svg docs/architecture.drawio
    go test ./internal/diagram

# Run the example project.
example:
    go run ./examples/todo

# Build the documentation site into site/ (needs Python).
docs:
    pip install --quiet -r docs/requirements.txt
    zensical build --strict

# Serve the documentation site on localhost while writing it.
docs-serve:
    zensical serve
