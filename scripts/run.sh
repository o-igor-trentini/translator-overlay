#!/bin/sh
# Sobe o Ollama se preciso, garante o modelo, compila e roda o overlay.
# Uso: scripts/run.sh [modelo]   (padrão: gemma3:4b)
set -eu
cd "$(dirname "$0")/.."
model="${1:-gemma3:4b}"
url=http://localhost:11434/api/version

if ! curl -sf "$url" >/dev/null; then
  brew services start ollama
  # O serviço demora alguns segundos para aceitar conexões.
  i=0
  until curl -sf "$url" >/dev/null; do
    i=$((i + 1))
    [ "$i" -ge 30 ] && { echo "Ollama não respondeu em 30 s" >&2; exit 1; }
    sleep 1
  done
fi

ollama show "$model" >/dev/null 2>&1 || ollama pull "$model"

MACOSX_DEPLOYMENT_TARGET=13.0 go build -o bin/translator-overlay .
exec ./bin/translator-overlay
