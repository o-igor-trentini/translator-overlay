# Translator Overlay

Overlay estilo Spotlight para consultar palavras desconhecidas enquanto você assiste filmes e séries com legenda, **sem sair da tela cheia**.

Aperte o atalho, digite a palavra e veja:

- **Dicionário**: pronúncia, classes gramaticais, definições e exemplos (via [dictionaryapi.dev](https://dictionaryapi.dev)).
- **Contexto**: uma explicação gerada por IA com os significados mais comuns, onde cada um é usado (formal, gíria, britânico ou americano), frases de exemplo e expressões. A explicação vem em português ou inglês; os exemplos ficam sempre em inglês.

A IA roda **localmente** com o [Ollama](https://ollama.com), sem custo e sem chave de API.

> Testado no macOS 27 (Apple Silicon). O código usa Wails v3, que também roda em Windows e Linux, mas essas plataformas ainda não foram testadas.

## Requisitos

- macOS com as Command Line Tools do Xcode (`xcode-select --install`)
- [Go](https://go.dev/dl/) 1.27 ou mais recente
- [Ollama](https://ollama.com) (ou outro fornecedor de IA, veja [Configuração](#configuração))

## Instalação

1. Instale o Ollama e baixe o modelo padrão (~3 GB):

   ```sh
   brew install ollama
   brew services start ollama
   ollama pull gemma3:4b
   ```

2. Clone e compile:

   ```sh
   git clone git@github.com:o-igor-trentini/translator-overlay.git
   cd translator-overlay
   go build -o bin/translator-overlay .
   ```

   Os avisos `ld: warning: ... built for newer 'macOS' version` são inofensivos. Para silenciá-los, compile com `MACOSX_DEPLOYMENT_TARGET=13.0 go build -o bin/translator-overlay .`.

3. Rode:

   ```sh
   ./bin/translator-overlay
   ```

   O app não abre janela nem aparece no Dock: ele fica esperando o atalho. Para encerrar, use `Ctrl+C` no terminal.

## Uso

| Ação | Tecla |
|---|---|
| Abrir / fechar o overlay | `Option+Space` |
| Buscar | `Enter` |
| Fechar | `Esc` (ou clicar fora) |
| Idioma da explicação | botões **PT** / **EN** no rodapé |

O overlay aparece por cima do app em tela cheia (navegador, IINA, QuickTime etc.) sem trocar de área de trabalho, e o foco volta para o vídeo quando ele fecha.

### Pausa automática

Se algo estiver tocando quando o overlay abre, o vídeo é pausado, e ele volta a tocar quando o overlay fecha. Um vídeo que você já tinha pausado continua pausado. Funciona com navegadores e players nativos, porque o app usa a tecla de mídia play/pause do sistema.

Na primeira execução, o macOS pede a permissão de **Acessibilidade** (Ajustes do Sistema → Privacidade e Segurança → Acessibilidade). Ao rodar pelo terminal, a permissão vai para o app do terminal. Depois de conceder, reinicie o overlay.

Limitações:
- Para saber se algo está tocando, o app verifica se algum programa está emitindo áudio. O Chrome mantém o áudio aberto por ~8 s depois de uma pausa, então, se você pausar à mão e abrir o overlay logo em seguida, o vídeo volta a tocar.
- Vídeos sem som não são pausados.
- A tecla de mídia vai para o último app que tocou mídia. Se for uma música de fundo (Spotify, Music), é ela que pausa.

A primeira busca depois de um tempo parado pode levar alguns segundos, porque o Ollama precisa carregar o modelo na memória.

## Configuração

A configuração fica em `~/Library/Application Support/translator-overlay/config.json`. O arquivo é criado quando você troca o idioma pela primeira vez, e você pode criá-lo à mão. Todos os campos são opcionais:

```json
{
  "explainLang": "pt",
  "shortcut": "Option+Space",
  "ai": {
    "provider": "ollama",
    "model": "gemma3:4b",
    "baseURL": "",
    "apiKey": ""
  }
}
```

### Fornecedores de IA

| `provider` | Para quê | `baseURL` padrão | `model` padrão | `apiKey` |
|---|---|---|---|---|
| `ollama` (padrão) | Ollama local | `http://localhost:11434/v1` | `gemma3:4b` | não precisa |
| `openai-compatible` | LM Studio, llama.cpp ou qualquer servidor compatível com a API da OpenAI | obrigatório (ex.: `http://localhost:1234/v1`) | obrigatório | se o servidor exigir |
| `openai` | OpenAI (pago) | `https://api.openai.com/v1` | obrigatório | obrigatória |
| `anthropic` | Claude (pago) | n/a | `claude-haiku-5-5` | obrigatória (ou a variável `ANTHROPIC_API_KEY`) |

Exemplo com outro modelo no Ollama (baixe antes com `ollama pull qwen2.5:7b`):

```json
{ "ai": { "provider": "ollama", "model": "qwen2.5:7b" } }
```

Um `provider` inválido ou sem um campo obrigatório faz o app parar já na inicialização, com uma mensagem dizendo o que falta. Reinicie o app depois de editar o arquivo.

> Os fornecedores `openai` e `anthropic` estão implementados, mas ainda não foram testados contra as APIs reais.

### Atalho

O padrão é `Option+Space` no macOS e `Ctrl+Shift+Space` nos outros sistemas (ainda não testados).

Troque o atalho pelo campo `shortcut` ou, sem editar o arquivo, pela variável de ambiente:

```sh
OVERLAY_SHORTCUT="Ctrl+Option+T" ./bin/translator-overlay
```

Evite `Cmd+Shift+Space`: no macOS 27 ele aciona a Siri.

## Solução de problemas

| Sintoma | Causa provável |
|---|---|
| `can't reach http://localhost:11434/v1, is the server running?` | O Ollama não está rodando: `brew services start ollama` |
| `model "..." not found` | O modelo não foi baixado: `ollama pull <modelo>` |
| O atalho não abre nada | Outro app usa o mesmo atalho; troque o `shortcut` |
| `Not found in the dictionary.` | O dicionário só cobre palavras em inglês e não tem gírias ou expressões; a seção Contexto continua funcionando |

## Arquitetura

O projeto segue o padrão ports/adapters: o núcleo não conhece Wails, HTTP nem nenhum SDK.

```
main.go                            só embute o frontend e chama o bootstrap
internal/bootstrap/                raiz de composição: lê a config, monta os adapters e injeta na UI
internal/lookup/                   núcleo: portas Dictionary e LLM, Service e prompt
internal/adapters/dictionaryapi/   Dictionary → dictionaryapi.dev
internal/adapters/openaicompat/    LLM → Ollama, LM Studio, llama.cpp, OpenAI
internal/adapters/anthropic/       LLM → Claude
internal/adapters/mediakey/        Player → tecla de mídia + CoreAudio (macOS)
internal/config/                   leitura e gravação do config.json
internal/ui/                       overlay Wails: janela, atalho e eventos
frontend/index.html                interface (HTML/JS puro, sem build)
```

Para adicionar um fornecedor de IA, crie um adapter que implemente `lookup.LLM`:

```go
Stream(ctx context.Context, system, user string, onText func(string)) error
```

e acrescente um `case` em `NewLLM`, em `internal/bootstrap/llm.go`.

O que muda de um sistema operacional para outro (atalho padrão, controle de mídia) fica em `internal/bootstrap/platform_<so>.go`. A UI recebe tudo pronto pelo struct `ui.Deps` e não conhece nenhuma implementação concreta.

## Desenvolvimento

```sh
go test ./...
go vet ./...
```
