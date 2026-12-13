.PHONY: test vet lint race tidy fmt imports build web-build web-check \
        audit-render audit-todo audit-deadcode audit-naming doc-freshness arch-cert \
        compilation quick cert

GOLANGCI ?= golangci-lint

# ============================================================================
# Standard Go gates
# ============================================================================

fmt:
	@echo "[fmt] Checking gofmt..."
	@out="$$(gofmt -l internal/ cmd/ scripts/)"; \
	if [ -n "$$out" ]; then echo "FAIL: gofmt"; echo "$$out"; exit 1; fi; \
	echo "PASS"

imports:
	@echo "[imports] Checking goimports..."
	@out="$$(goimports -l internal/ cmd/ scripts/)"; \
	if [ -n "$$out" ]; then echo "FAIL: goimports"; echo "$$out"; exit 1; fi; \
	echo "PASS"

vet:
	@echo "[vet] Running go vet..."
	@go vet ./... && echo "PASS" || (echo "FAIL" && exit 1)

lint:
	@echo "[lint] Running staticcheck..."
	@staticcheck ./... && echo "PASS" || (echo "FAIL" && exit 1)
	@echo "[lint] Running golangci-lint..."
	@$(GOLANGCI) run ./... && echo "PASS" || (echo "FAIL" && exit 1)

test:
	@echo "[test] Running tests..."
	@go test ./... && echo "PASS" || (echo "FAIL" && exit 1)

race:
	@echo "[race] Running race detector..."
	@go test -race ./... && echo "PASS" || (echo "FAIL" && exit 1)

tidy:
	@echo "[tidy] Running go mod tidy..."
	@go mod tidy && echo "PASS" || (echo "FAIL" && exit 1)

build:
	@echo "[build] Running go build..."
	@go build ./... && echo "PASS" || (echo "FAIL" && exit 1)

# ============================================================================
# Frontend gates
# ============================================================================

web-build:
	@echo "[web] Building frontend..."
	@cd web && bun install --frozen-lockfile && bun run build && echo "PASS"

web-check:
	@echo "[web] Checking frontend..."
	@cd web && bun run check && echo "PASS"

# ============================================================================
# Architectural certification gates
# ============================================================================

audit-render:
	@echo "[arch] Render purity audit..."
	@if grep -Eq '\.SetWidth|\.SetHeight|\.Width =|\.Height =|\.Focus\(\)|\.Blur\(\)|\.SetValue' internal/tui/render_*.go; then \
		echo "  FAIL: render mutation detected"; \
		exit 1; \
	else \
		echo "  PASS: no render mutations"; \
	fi

audit-todo:
	@echo "[arch] TODO audit..."
	@if grep -rn 'TODO\|FIXME\|HACK\|XXX' internal/tui/*.go | grep -v '_test.go' | grep . > /dev/null 2>&1; then \
		echo "  FAIL: TODOs found"; \
		exit 1; \
	else \
		echo "  PASS: no TODOs"; \
	fi

audit-deadcode:
	@echo "[arch] Dead code audit..."
	@out="$$(staticcheck ./... 2>&1)"; \
	if printf '%s' "$$out" | grep -q U1000; then \
		echo "  FAIL: unused code found"; \
		printf '%s\n' "$$out" | grep U1000; \
		exit 1; \
	else \
		echo "  PASS: no dead code"; \
	fi

audit-naming:
	@echo "[arch] Binary and release naming audit..."
	@fail=0; \
	grep -Eq '^[[:space:]]*project_name:[[:space:]]*pulse$$' .goreleaser.yml || { echo "  FAIL: goreleaser project_name must be pulse"; fail=1; }; \
	grep -Fq 'binary: pulse' .goreleaser.yml || { echo "  FAIL: goreleaser binary must be pulse"; fail=1; }; \
	grep -Fq 'FILE_NAME="pulse-$${VERSION}-' .github/workflows/release.yml || { echo "  FAIL: release assets must use the pulse- prefix"; fail=1; }; \
	grep -Fq 'ENTRYPOINT ["pulse"]' Dockerfile || { echo "  FAIL: Docker entrypoint must be pulse"; fail=1; }; \
	grep -Fq 'target_path="$${target_dir}/pulse$${exe_suffix}' install.sh || { echo "  FAIL: installer target must be pulse with the platform suffix"; fail=1; }; \
	if [ "$$fail" -ne 0 ]; then exit 1; fi; \
	echo "  PASS: binary and release artifacts are lowercase pulse"

doc-freshness:
	@echo "[arch] Documentation freshness audit..."
	@for doc in README.md ARCHITECTURE.md RENDERING.md \
		internal/tui/README.md internal/tui/STATE_OWNERSHIP.md \
		internal/tui/COMPARE_CONSTITUTION.md internal/tui/COMPARE_WORKFLOW.md; do \
		if [ -f "$$doc" ]; then \
			echo "  OK: $$doc"; \
		else \
			echo "  MISSING: $$doc"; \
			exit 1; \
		fi \
	done; echo "  PASS"

# ============================================================================
# Certification suite
# ============================================================================

compilation: fmt imports vet build tidy
	@echo "[compilation] All compilation gates PASS"

quick: test lint
	@echo "[quick] All quick gates PASS"

arch-cert: audit-render audit-todo audit-deadcode audit-naming doc-freshness
	@echo "[arch] All architectural gates PASS"

cert: compilation quick race arch-cert
	@echo ""
	@echo "=========================================="
	@echo "  ALL CERTIFICATION GATES PASS"
	@echo "=========================================="
