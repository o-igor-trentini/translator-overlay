import { $, el, listOf } from './dom.js';
import { state } from './state.js';
import { t } from './i18n.js';

// Rótulos do template pedido em internal/lookup (systemPrompt), na ordem de exibição.
const sections = [
  ['MEANING', 'ai.meaning'],
  ['EXAMPLE', 'ai.examples'],
  ['PHRASE', 'ai.phrases'],
];
const unquote = t => t.replace(/^["“]|["”]$/g, '');
const item = {
  MEANING: t => {
    const [, tag = '', rest = t] = t.match(/^\(([^)]*)\)\s*(.*)/) ?? [];
    const li = el('li');

    if (tag) li.append(el('span', 'tag', tag));

    li.append(rest);

    return li;
  },
  EXAMPLE: t => el('li', 'ex', '“' + unquote(t) + '”'),
  PHRASE: t => {
    const [p, ...rest] = t.split(/\s+[—–-]\s+/);
    const li = el('li');

    li.append(el('b', '', p), rest.length ? ' — ' + rest.join(' — ') : '');

    return li;
  },
};

// Linha sem rótulo continua o último item: o modelo às vezes quebra uma frase em duas linhas.
export function parseExplain(text) {
  const items = {};
  let last = null,
    correction = '',
    note = '';

  for (const line of text.split('\n')) {
    const m = line.match(/^\s*(CORRECTION|NOTE|MEANING|EXAMPLE|PHRASE)\s*:\s*(.*)/i);
    if (m && m[1].toUpperCase() === 'CORRECTION') {
      correction = m[2].trim();
      last = null;
    } else if (m && m[1].toUpperCase() === 'NOTE') {
      note = m[2].trim();
      last = null;
    } else if (m) {
      last = m[1].toUpperCase();
      (items[last] ??= []).push(m[2].trim());
    } else if (last && line.trim()) {
      items[last].push(items[last].pop() + ' ' + line.trim());
    }
  }

  return { correction, note, items };
}

// Remonta tudo a cada pedaço: o texto é curto e a última linha pode chegar pela metade.
export function renderExplain() {
  const { explainText, lastWord } = state;
  const { correction, note, items } = parseExplain(explainText);
  const nodes = [];

  // Modelos pequenos repetem a própria palavra como correção.
  if (correction && correction.toLowerCase() !== lastWord.toLowerCase()) {
    nodes.push(el('p', 'note', t('ai.correction', { word: correction })));
  }

  // NOTE só vem nas frases (phrasePrompt): diz por que a frase não faz sentido.
  if (note) nodes.push(el('p', 'note', note));

  for (const [k, title] of sections) {
    const list = (items[k] ?? []).filter(Boolean);
    if (list.length) nodes.push(el('h2', '', t(title)), listOf(list.map(item[k])));
  }

  // Modelo que ignorou o template: mostra o texto como veio.
  if (!items.MEANING && !items.EXAMPLE && !items.PHRASE && explainText.trim()) {
    nodes.push(el('p', 'raw', explainText.trim()));
  }

  $('explain').replaceChildren(...nodes);
}
