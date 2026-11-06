# Translator Overlay

Overlay estilo Spotlight para consultar palavras desconhecidas enquanto você assiste filmes e séries com legenda, **sem sair da tela cheia**.

Aperte o atalho, digite a palavra e veja:

- **Dicionário**: pronúncia, classes gramaticais, definições e exemplos (via [dictionaryapi.dev](https://dictionaryapi.dev)). Com a explicação em português e a IA ligada, a classe e as definições aparecem traduzidas; os exemplos ficam em inglês.
- **Pronúncia em áudio**: o botão 🔈 ao lado da palavra toca a gravação do dicionário. Quando não há gravação (frases, dicionário desligado ou fora do ar), quem fala é a voz do sistema.
- **Explicação por IA**: sempre no mesmo formato, com as seções **Meaning** (cada significado com classe gramatical e registro: formal, informal, gíria, britânico ou americano), **Examples** e **Phrases** (expressões comuns). Se a palavra parecer escrita errado, aparece qual foi entendida. A explicação vem em português ou inglês; os exemplos ficam sempre em inglês.
- **Só inglês**: o resultado aparece de uma vez, quando o dicionário e a IA terminam; até lá, o overlay mostra um indicador de carregamento. Se a IA disser que a busca não é inglês (ex.: "bom dia"), aparece só um aviso, e a busca não fica no histórico. Uma palavra que também existe em inglês, como "salve" (pomada), aparece normalmente. Com a IA desligada não há essa checagem.
- **Frases e expressões**: com espaço no meio (`break a leg`), a busca vai só para a IA, no mesmo formato. Ela diz também se a frase não faz sentido ou não soa natural, e mostra a versão correta.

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

   Atalho para o dia a dia: `make run` sobe o Ollama se ele estiver parado, baixa o modelo se faltar, compila e roda. Para outro modelo, passe o nome: `make run MODEL=qwen2.5:7b`.

## Uso

| Ação | Tecla |
|---|---|
| Abrir / fechar o overlay | `Option+Space` |
| Buscar | `Enter` |
| Fechar | `Esc` (ou clicar fora) |
| Ajustes | `Cmd+,` ou o botão **Settings** no rodapé. Lá dentro, `Cmd+S` salva e `Esc` volta para a busca |

O overlay aparece por cima do app em tela cheia (navegador, IINA, QuickTime etc.) sem trocar de área de trabalho, e o foco volta para o vídeo quando ele fecha.

### Pausa automática

Se algo estiver tocando quando o overlay abre, o vídeo é pausado, e ele volta a tocar quando o overlay fecha. Um vídeo que você já tinha pausado continua pausado. Funciona com navegadores e players nativos, porque o app usa a tecla de mídia play/pause do sistema.

Na primeira execução, o macOS pede a permissão de **Acessibilidade** (Ajustes do Sistema → Privacidade e Segurança → Acessibilidade). Ao rodar pelo terminal, a permissão vai para o app do terminal. Depois de conceder, reinicie o overlay.

Limitações:
- Para saber se algo está tocando, o app verifica se algum programa está emitindo áudio. O Chrome mantém o áudio aberto por ~8 s depois de uma pausa, então, se você pausar à mão e abrir o overlay logo em seguida, o vídeo volta a tocar.
- Vídeos sem som não são pausados.
- A tecla de mídia vai para o último app que tocou mídia. Se for uma música de fundo (Spotify, Music), é ela que pausa.

### Histórico

Com o campo vazio, o overlay lista as últimas palavras buscadas; clique numa delas ou use `↓`/`↑` e `Enter`. Uma palavra que já está no histórico responde na hora, sem consultar o dicionário nem a IA. A explicação é guardada por idioma e tamanho: trocar o idioma nos ajustes gera e guarda outra. O botão **Regenerate**, no rodapé, pede uma explicação nova e substitui a salva.

O histórico fica em `~/Library/Application Support/translator-overlay/history.json`. Para apagá-lo, use **Clear history** nos ajustes.

### Vocabulário

A ★ ao lado da palavra a guarda no vocabulário, junto com o resultado: ela continua respondendo na hora mesmo depois de sair do histórico. Clique de novo para tirar. O vocabulário não tem limite, e **Clear history** não mexe nele.

Para estudar no [Anki](https://apps.ankiweb.net), use **Export** nos ajustes. O app grava `~/Downloads/translator-overlay-vocabulary.txt`, com um cartão por palavra: a palavra na frente e, no verso, a pronúncia, os significados e os exemplos da explicação (ou as definições do dicionário, se não houver explicação). No Anki (2.1.54 ou mais recente), use **Arquivo → Importar**: o separador e o HTML já vêm configurados no arquivo. Exportar de novo leva tudo outra vez, e o Anki atualiza os cartões que já existem.

O vocabulário fica em `~/Library/Application Support/translator-overlay/vocabulary.json`. Se o arquivo estiver ilegível, o app guarda uma cópia em `vocabulary.json.bad` e começa vazio.

### Desempenho

Ao abrir, o overlay já pede ao Ollama para carregar o modelo na memória enquanto você digita, então a primeira busca depois de um tempo parado espera menos. Fechar o overlay no meio de uma busca interrompe a IA, para ela não disputar a máquina com o vídeo; ao reabrir, a busca recomeça.

## Configuração

Tudo é configurado na tela de ajustes do overlay (`Cmd+,` ou **Settings**), e as mudanças valem na hora, sem reiniciar o app:

| Ajuste | Padrão |
|---|---|
| Idioma da interface | inglês (também em português) |
| Tema (sistema, claro ou escuro; sistema segue a aparência do macOS) | sistema |
| Atalho | `Option+Space` no macOS, `Ctrl+Shift+Space` nos outros sistemas (ainda não testados). Clique no campo e aperte a combinação; evite `Cmd+Shift+Space`, que no macOS 27 aciona a Siri |
| Iniciar com o computador | desligado |
| Tamanho do histórico (palavras guardadas, de 1 a 50) | 10 |
| Nível de log (o que o app escreve no log: só erros, avisos, normal ou debug) | normal |
| Busca no dicionário | ligada |
| Explicação por IA | ligada |
| Tamanho da explicação | longa (a curta traz só o significado principal e dois exemplos) |
| Idioma da explicação | português |
| Fornecedor de IA, modelo, URL do servidor e chave (só aparecem os campos que o fornecedor usa) | Ollama local com `gemma3:4b` |

Pelo menos uma das duas funções (dicionário ou IA) precisa ficar ligada. Uma configuração de IA inválida não impede o app de abrir: a explicação mostra o erro até você corrigir nos ajustes.

As configurações ficam em `~/Library/Application Support/translator-overlay/config.json`. O arquivo só pode ser lido pelo seu usuário, porque pode conter a chave de API. Não é preciso editá-lo à mão; ele só serve para backup.

**Iniciar com o computador** registra um LaunchAgent em `~/Library/LaunchAgents/` apontando para o binário que está rodando. Ative a opção rodando `bin/translator-overlay`, não `go run`, e ative de novo se mover o binário.

### Fornecedores de IA

| Fornecedor | Para quê | Base URL padrão | Modelo padrão | Chave |
|---|---|---|---|---|
| Ollama (padrão) | Ollama local | `http://localhost:11434/v1` | `gemma3:4b` | não precisa |
| OpenAI-compatible | LM Studio, llama.cpp ou qualquer servidor compatível com a API da OpenAI | obrigatória (ex.: `http://localhost:1234/v1`) | obrigatório | se o servidor exigir |
| OpenAI | OpenAI (pago) | `https://api.openai.com/v1` | obrigatório | obrigatória |
| Anthropic | Claude (pago) | n/a | `claude-haiku-5-5` | obrigatória |

Para usar outro modelo no Ollama, baixe antes (`ollama pull qwen2.5:7b`) e digite o nome no campo Modelo.

> Os fornecedores OpenAI e Anthropic estão implementados, mas ainda não foram testados contra as APIs reais.

## Solução de problemas

Quando uma integração falha, o overlay mostra um aviso curto com o botão **Try again**. O erro técnico completo vai para o log do app.

| Aviso | Causa provável |
|---|---|
| `Couldn't reach the AI.` | O Ollama não está rodando: `brew services start ollama` |
| `The AI model wasn't found.` | O modelo não foi baixado (`ollama pull <modelo>`) ou o nome está errado nos ajustes |
| `The AI rejected the API key.` | Chave de API inválida ou sem permissão; corrija nos ajustes |
| `The AI isn't set up yet.` | Falta configurar o fornecedor de IA nos ajustes |
| `The dictionary is offline right now.` | O dictionaryapi.dev está fora do ar (o app já tenta de novo uma vez); espere e tente outra vez |
| `Too many lookups in a row.` / `The AI is busy right now.` | Limite de uso do serviço; espere alguns segundos |
| `Not found in the dictionary.` | O dicionário só cobre palavras em inglês e não tem gírias ou expressões; a explicação por IA continua funcionando |
| O atalho não abre nada | Outro app usa o mesmo atalho; escolha outro nos ajustes. Se o sistema recusar o atalho salvo na inicialização, o app volta para o padrão (`Option+Space`) |

## Desenvolvimento

Arquitetura, comandos e regras de código estão no [CONTRIBUTING.md](CONTRIBUTING.md).
