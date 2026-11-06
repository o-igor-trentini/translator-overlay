package ui

// Vocabulário: palavras marcadas com ★, guardadas com uma cópia do resultado
// e exportadas como arquivo de importação do Anki.

import (
	"cmp"
	"fmt"
	"html"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"translator-overlay/internal/config"
	"translator-overlay/internal/history"
	"translator-overlay/internal/lookup"
)

type VocabToggle struct {
	Word string `json:"word"`
	On   bool   `json:"on"`
}

type VocabExported struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// O Anki lê os cabeçalhos e importa sem perguntar o separador. Reimportar
// atualiza as notas que já existem, então a exportação sempre leva tudo.
const vocabFile = "translator-overlay-vocabulary.txt"

// toggleVocab copia o resultado do histórico: assim a palavra salva continua
// respondendo na hora depois de sair dele.
func (o *overlay) toggleVocab(req VocabToggle) {
	log := o.log.With("trace_id", newTraceID(), "op", "toggle_vocab", "word", req.Word)

	var err error

	if req.On {
		e, _ := o.history.Get(req.Word)
		err = o.vocab.Update(req.Word, func(v *history.Entry) {
			// Vindo do próprio vocabulário, a entrada do histórico pode estar vazia.
			if e.Dict != nil {
				v.Dict = e.Dict
			}

			maps.Copy(v.Explain, e.Explain)
			maps.Copy(v.DictTr, e.DictTr)
		})
	} else {
		err = o.vocab.Remove(req.Word)
	}

	if err != nil {
		log.Error("save vocabulary failed", "err", err)
	}

	// A lista real volta para a tela, inclusive quando a gravação falhou.
	o.emit(evVocab, o.vocab.Words())
}

func (o *overlay) exportVocab() {
	log := o.log.With("trace_id", newTraceID(), "op", "export_vocab")

	o.mu.Lock()
	cfg := o.cfg
	o.mu.Unlock()

	var b strings.Builder

	b.WriteString("#separator:tab\n#html:true\n")

	words := o.vocab.Words()
	for _, w := range words {
		e, _ := o.vocab.Get(w)
		fmt.Fprintf(&b, "%s\t%s\n", field(e.Word), ankiBack(e, cfg))
	}

	path := filepath.Join(o.downloads, vocabFile)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		log.Error("export vocabulary failed", "err", err)
		o.emit(evSettingsError, settingsError(errExportVocab))

		return
	}

	log.Info("vocabulary exported", "path", path, "words", len(words))
	o.emit(evVocabExported, VocabExported{Path: path, Count: len(words)})
}

// ankiBack monta o verso do cartão com a explicação no idioma e tamanho atuais
// ou, sem ela, qualquer outra guardada; sem explicação, as definições do dicionário.
func ankiBack(e history.Entry, cfg config.Config) string {
	var lines []string

	if len(e.Dict) > 0 && e.Dict[0].Phonetic != "" {
		lines = append(lines, field(e.Dict[0].Phonetic))
	}

	version := lookup.PromptVersion
	if lookup.IsPhrase(e.Word) {
		version = lookup.PhrasePromptVersion
	}

	text := e.Explain[history.ExplainKey(version, cfg.ExplainLang, cfg.ExplainLength)]
	if text == "" {
		for _, k := range slices.Sorted(maps.Keys(e.Explain)) {
			text = cmp.Or(text, e.Explain[k])
		}
	}

	sections := lookup.Sections(text)

	switch {
	case len(sections["MEANING"])+len(sections["EXAMPLE"]) > 0:
		for _, m := range sections["MEANING"] {
			lines = append(lines, field(m))
		}

		for _, ex := range sections["EXAMPLE"] {
			lines = append(lines, "<i>"+field(ex)+"</i>")
		}
	case text != "":
		// Modelo que ignorou o template: vai o texto como veio.
		lines = append(lines, field(text))
	default:
		senses := lookup.Senses(e.Dict)
		defs := e.DictTr[cfg.ExplainLang]

		for i, s := range senses {
			def := s.Definition
			if len(defs) == len(senses) {
				def = defs[i]
			}

			lines = append(lines, field(fmt.Sprintf("(%s) %s", lookup.PartOfSpeech(s.PartOfSpeech, cfg.ExplainLang), def)))
		}
	}

	return strings.Join(lines, "<br>")
}

// field escapa o texto para HTML; tab e quebra de linha quebrariam o arquivo.
func field(s string) string {
	s = html.EscapeString(strings.TrimSpace(s))

	return strings.NewReplacer("\t", " ", "\r", "", "\n", "<br>").Replace(s)
}
