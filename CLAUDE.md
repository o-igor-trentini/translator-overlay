# Translator Overlay

O `README.md` cobre o projeto, a instalação, os comandos e a arquitetura. Aqui ficam só as regras de trabalho.

## Restrições do projeto

- `internal/lookup` não importa Wails, HTTP nem SDKs. Os adapters são montados só em `internal/bootstrap`.
- Configuração só pela tela de ajustes, salva em `config.json`. Nada de variáveis de ambiente.
- Orçamento zero: a IA padrão é o Ollama local. APIs pagas entram só como adapters opcionais.

## Diretrizes

- Seja focado e objetivo.

### Comentários

- Só os relevantes, em PT-BR com acentuação.
- Explique só o que não é óbvio (o porquê, uma armadilha, um limite), não a função inteira.

### Documentação

- Objetiva e breve, em PT-BR, com linguagem humana.
- Sem enrolação, narrativa ou verbosidade desnecessária.

### Testes

- Sempre que possível, escreva testes novos ou atualize os existentes junto com a mudança.
- Use formato de tabela (`tests := []struct{ name string; ... }` + `t.Run(tt.name, ...)`) quando houver mais de um caso.
- Em Go:
  - use Testify: `require` para o que deve interromper o teste, `assert` para o resto;
  - chame `t.Parallel()` no teste e em cada subteste, sempre que possível. A exceção são os testes que usam `t.Setenv` ou estado global, porque `t.Setenv` não funciona em teste paralelo.
