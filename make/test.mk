.PHONY: test test-go test-e2e fmt

# wsl cobra o espaçamento descrito em CONTRIBUTING.md (Formatação).
WSL := go run github.com/bombsimon/wsl/v5/cmd/wsl@v5.9.0 -enable after-block

test: test-go test-e2e ## todos os testes

test-go: ## go vet + wsl + go test
	go vet ./...
	$(WSL) ./...
	go test ./...

# npm ci e playwright install só baixam algo na primeira vez.
test-e2e: ## testes da interface (Playwright)
	cd e2e && npm ci --silent && npx playwright install webkit && npx playwright test

fmt: ## aplica gofmt e o espaçamento do wsl no Go
	gofmt -w .
	$(WSL) -fix ./...
