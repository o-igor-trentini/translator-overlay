# Contribuindo

Como o projeto é organizado e as regras para mudar o código. Instalação e uso estão no [README](README.md).

## Comandos

```sh
make            # lista os alvos
make run        # sobe o Ollama, compila e roda o overlay
make test       # todos os testes
make test-go    # go vet + wsl (espaçamento) + go test
make test-js    # Prettier + ESLint no JS, sem alterar nada
make test-e2e   # testes da interface (Playwright)
make fmt        # formata Go (gofmt + wsl) e JS (Prettier + ESLint)
```

Os testes em `e2e/` abrem o `frontend/` no WebKit (o mesmo motor do app no macOS), no tamanho da janela, com um `/wails/runtime.js` falso (`e2e/wails-runtime.js`). O teste simula o Go disparando eventos com `window.__wails.fire` e confere o que a UI emitiu em `window.__wails.emitted`. Não precisam do app, do Wails nem do Ollama.

## Arquitetura

O projeto segue o padrão ports/adapters: o núcleo não conhece Wails, HTTP nem nenhum SDK.

```
main.go                            só embute o frontend e chama o bootstrap
internal/bootstrap/                raiz de composição: lê a config, monta o logger e os adapters e injeta na UI
internal/lookup/                   núcleo: portas Dictionary e LLM, Service, prompt e tradução das definições
internal/adapters/dictionaryapi/   Dictionary → dictionaryapi.dev
internal/adapters/openaicompat/    LLM → Ollama, LM Studio, llama.cpp, OpenAI
internal/adapters/anthropic/       LLM → Claude
internal/adapters/mediakey/        Player → tecla de mídia + CoreAudio (macOS)
internal/adapters/httpstatus/      status HTTP → tipo de erro do lookup, usado pelos adapters
internal/config/                   leitura e gravação do config.json
internal/history/                  histórico e cache das buscas (history.json); o vocabulário (vocabulary.json) usa o mesmo Store, sem limite
internal/jsonfile/                 leitura e gravação dos arquivos JSON (config e histórico)
internal/ui/                       overlay Wails: janela, atalho, ajustes e eventos
frontend/                          interface (HTML/CSS/JS puro, sem build)
  index.html                       só a marcação: busca, resultados, ajustes e rodapé
  css/                             tokens.css (variáveis), base.css (peças comuns), um arquivo por tela
  js/                              ES modules: main.js liga tudo; lookup.js (busca), explain.js (resposta da IA), settings.js (ajustes), i18n.js (textos em inglês e português), events.js (nomes dos eventos)
Makefile, make/                    alvos de desenvolvimento, um arquivo por área
e2e/                               testes da interface com Playwright
```

Para adicionar um fornecedor de IA, crie um adapter que implemente `lookup.LLM`:

```go
Stream(ctx context.Context, log *slog.Logger, system, user string, onText func(string)) error
```

acrescente a constante em `config.Provider` (e o padrão em `config.ProviderDefaults`, se houver), um `case` em `NewLLM`, em `internal/bootstrap/llm.go`, e a opção em `index.html` e em `providers`, no `settings.js`.

O que muda de um sistema operacional para outro (atalho padrão, controle de mídia) fica em `internal/bootstrap/platform_<so>.go`. A UI recebe tudo pronto pelo struct `ui.Deps` e não conhece nenhuma implementação concreta.

As saídas de log ficam em `internal/bootstrap/logger.go`: hoje só stdout. Para gravar também em arquivo ou SQLite, acrescente um `slog.Handler` à lista.

## Restrições do projeto

- `internal/lookup` não importa Wails, HTTP nem SDKs. Os adapters são montados só em `internal/bootstrap`.
- Configuração só pela tela de ajustes, salva em `config.json`. Nada de variáveis de ambiente.
- Orçamento zero: a IA padrão é o Ollama local. APIs pagas entram só como adapters opcionais.

## Diretrizes

### Formatação

Vale para Go e JS. O objetivo é separar o código em blocos que se leem de uma vez. O `make fmt` aplica e o `make test` cobra: no Go, com `gofmt` e o linter `wsl`; no JS, com Prettier (`e2e/.prettierrc.json`: aspas simples, indentação de 2 espaços) e o ESLint (`e2e/eslint.config.js`: regras recomendadas mais a de espaçamento). As ferramentas do JS ficam no `e2e/` porque é o único lugar com npm.

- Linha em branco antes e depois de cada bloco (`if`, `for`, `switch`, `select`, função anônima de várias linhas), salvo quando ele abre ou fecha o escopo.
- Declarações seguidas ficam juntas, sem linha em branco entre elas, e separadas do resto por uma linha em branco.
- A variável usada pelo bloco é declarada logo acima dele, sem linha em branco; as outras ficam no grupo de cima.
- `return` depois de um bloco ganha linha em branco antes.

```go
lang = NormalizeLang(lang)
phrase := IsPhrase(word)
short := length == LengthShort

prompt, label := systemPrompt(lang, short), "Word"
if phrase {
	prompt, label = phrasePrompt(lang, short), "Expression"
}

user := fmt.Sprintf("%s: %s\nAnswer in %s.", label, word, langNames[lang])

return s.LLM.Stream(ctx, log, prompt, user, onText)
```

### Comentários

- Só os relevantes, em PT-BR com acentuação.
- Explique só o que não é óbvio (o porquê, uma armadilha, um limite), não a função inteira.

### Documentação

- Objetiva e breve, em PT-BR, com linguagem humana.
- Sem enrolação, narrativa ou verbosidade desnecessária.

### Parâmetros

- `ctx` vem primeiro; o logger (`log *slog.Logger`) vem em segundo. Sem `ctx`, o logger vem primeiro.

### Logs

- Use `log/slog`, nunca o pacote `log`.
- Componente de vida longa (overlay, controle de mídia) recebe o logger na criação. Operação por requisição (portas, `lookup.Service`) recebe por parâmetro, para carregar os atributos daquela requisição.
- Cada camada acrescenta o que sabe com `log.With(...)` e passa adiante, sem repetir o que veio de cima. `WithGroup` só para atributos próprios de um adapter (ex.: `openaicompat.model`).
- Toda operação disparada pelo usuário (lookup, gravar ajustes) ganha um `trace_id` (`newTraceID` em `internal/ui`) no início; todas as linhas dela, inclusive as dos adapters, o carregam.
- Mensagem fixa e curta; o que varia vai em atributo: `log.Error("lookup failed", "err", err)`. Chaves em snake_case: `trace_id`, `req_id`, `word`, `op`, `provider`, `model`, `status`, `err`, `duration`.
- Níveis: `Error` para falha que o usuário vê; `Warn` para degradação recuperada (retry, atalho de reserva, IA desligada); `Info` para ciclo de vida; `Debug` para detalhe por requisição.
- Adapters devolvem o erro sem logá-lo; quem trata decide o nível. Assim o erro não aparece duas vezes.
- Nunca passe logger nil. Em teste, use `slog.New(slog.DiscardHandler)`, ou um `slog.NewJSONHandler` sobre um buffer para conferir o que foi logado.

### Interface

- Espaço, raio, tamanho de fonte, cor e altura de controle vêm dos tokens em `frontend/css/tokens.css`. Não escreva `px` ou cor solta nas regras: use um token existente ou crie um novo lá.
- Todo texto visível fica em `frontend/js/i18n.js`, em `en` e `pt`. No HTML, use `data-i18n` (ou `data-i18n-placeholder`, `-title`, `-aria-label`); no JS, `t("chave")`.
- Erro que o Go manda para a UI vai como código (`dictCodes`, `aiCodes`, `settingsCodes` em `internal/ui`), e a frase fica no `i18n.js`. O `TestCodesHaveTranslations` falha se faltar a frase.

### Valores fixos

- Valor com conjunto fechado vira tipo com constantes, não string solta: `lookup.Lang`, `lookup.Length`, `config.Provider`.
- Nome de evento entre Go e frontend fica em `internal/ui/events.go` e em `frontend/js/events.js`. O `TestEventsMatchFrontend` falha se as listas divergirem.

### Testes

- Sempre que possível, escreva testes novos ou atualize os existentes junto com a mudança.
- Use formato de tabela (`tests := []struct{ name string; ... }` + `t.Run(tt.name, ...)`) quando houver mais de um caso.
- Em Go:
  - use Testify: `require` para o que deve interromper o teste, `assert` para o resto;
  - chame `t.Parallel()` no teste e em cada subteste, sempre que possível. A exceção são os testes que usam `t.Setenv` ou estado global, porque `t.Setenv` não funciona em teste paralelo.
