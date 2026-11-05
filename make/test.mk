.PHONY: test test-go test-js test-e2e fmt js-deps

# wsl cobra o espaçamento descrito em CONTRIBUTING.md (Formatação).
WSL := go run github.com/bombsimon/wsl/v5/cmd/wsl@v5.9.0 -enable after-block

# Prettier e ESLint moram no e2e/, o único lugar com npm, mas rodam da raiz para alcançar o frontend.
JS       := 'frontend/js/**/*.js' 'e2e/*.js'
PRETTIER := e2e/node_modules/.bin/prettier --config e2e/.prettierrc.json
ESLINT   := e2e/node_modules/.bin/eslint -c e2e/eslint.config.js frontend/js e2e

test: test-go test-js test-e2e ## todos os testes

test-go: ## go vet + wsl + go test
	go vet ./...
	$(WSL) ./...
	go test ./...

test-js: js-deps ## Prettier + ESLint no JS, sem alterar nada
	$(PRETTIER) --check $(JS)
	$(ESLINT)

# npm ci e playwright install só baixam algo na primeira vez.
test-e2e: js-deps ## testes da interface (Playwright)
	cd e2e && npx playwright install webkit && npx playwright test

fmt: js-deps ## formata Go (gofmt + wsl) e JS (Prettier + ESLint)
	gofmt -w .
	$(WSL) -fix ./...
	$(PRETTIER) --write --log-level warn $(JS)
	$(ESLINT) --fix

js-deps:
	cd e2e && npm ci --silent
