MODEL      ?= gemma3:4b
OLLAMA_URL := http://localhost:11434/api/version

.PHONY: run build ollama

run: ollama build ## sobe o Ollama, compila e roda (outro modelo: make run MODEL=qwen2.5:7b)
	./bin/translator-overlay

build: ## compila em bin/translator-overlay
	MACOSX_DEPLOYMENT_TARGET=13.0 go build -o bin/translator-overlay .

# O serviço demora alguns segundos para aceitar conexões depois de iniciado.
ollama: ## sobe o Ollama se estiver parado e baixa o modelo se faltar
	@curl -sf $(OLLAMA_URL) >/dev/null || { \
		brew services start ollama; \
		i=0; until curl -sf $(OLLAMA_URL) >/dev/null; do \
			i=$$((i + 1)); [ $$i -ge 30 ] && { echo "Ollama não respondeu em 30 s" >&2; exit 1; }; sleep 1; \
		done; }
	@ollama show $(MODEL) >/dev/null 2>&1 || ollama pull $(MODEL)
