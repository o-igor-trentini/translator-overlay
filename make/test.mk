.PHONY: test test-go test-e2e

test: test-go test-e2e ## todos os testes

test-go: ## go vet + go test
	go vet ./...
	go test ./...

# npm ci e playwright install só baixam algo na primeira vez.
test-e2e: ## testes da interface (Playwright)
	cd e2e && npm ci --silent && npx playwright install chromium && npx playwright test
