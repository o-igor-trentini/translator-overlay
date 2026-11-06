import * as wails from '/wails/runtime.js';
import { ev } from './events.js';
import { $, el, listOf } from './dom.js';
import { state } from './state.js';
import { renderExplain } from './explain.js';
import { t, setUILang } from './i18n.js';

const q = $('q'),
  dict = $('dict'),
  explainBox = $('explainBox');

function alertBox(message) {
  const box = el('div', 'alert');

  box.setAttribute('role', 'status');

  const retry = el('button', '', t('retry'));

  retry.addEventListener('click', () => {
    lookup(state.lastWord);
    q.focus();
  });

  box.append(el('span', '', message), retry);

  return box;
}

// Com o campo vazio, a lista do histórico toma o lugar do resultado.
export function renderRecent() {
  const on = !q.value.trim() && state.recent.length > 0;
  const items = state.recent.map(w => {
    const b = el('button', 'icon', w);

    b.type = 'button';
    b.addEventListener('click', () => {
      q.value = w;
      lookup(w);
      q.focus();
    });

    const li = el('li');

    li.append(b);

    return li;
  });

  $('recent').replaceChildren(...(on ? [el('h2', 'caps', t('recent.title')), listOf(items)] : []));

  for (const id of ['head', 'dict', 'explainBox']) $(id).hidden = on;

  $('loading').hidden = on || !loading();
  $('regen').hidden = on || !state.canRegen;
}

// Áudio do dicionário quando há; senão a voz do sistema, que também lê frases
// e cobre o dicionário desligado ou fora do ar.
function speak(text, audio) {
  speechSynthesis.cancel();

  const say = () => speechSynthesis.speak(Object.assign(new SpeechSynthesisUtterance(text), { lang: 'en-US' }));
  if (!audio) return say();

  new Audio(audio).play().catch(say);
}

function speakButton(text, audio) {
  const b = el('button', 'icon');

  b.id = 'speak';
  b.type = 'button';
  b.ariaLabel = b.title = t('lookup.speak');
  b.addEventListener('click', () => speak(text, audio));

  return b;
}

const saved = word => state.vocab.some(w => sameWord(w, word));

// A estrela mostra o que o Go confirmou (ev.vocab), não só o clique.
function saveButton(word) {
  const b = el('button', 'icon');

  b.id = 'save';
  b.type = 'button';
  b.ariaLabel = b.title = t('lookup.save');
  b.ariaPressed = saved(word);
  b.addEventListener('click', () => wails.Events.Emit(ev.vocabToggle, { word, on: !saved(word) }));

  return b;
}

const loading = () => state.pending.dict || state.pending.ai;
// Mesma regra de lookup.IsPhrase no Go: frase não vai ao dicionário.
const isPhrase = word => /\s/.test(word);
const sameWord = (a, b) => a.toLowerCase() === b.toLowerCase();

// fresh pede ao Go uma explicação nova no lugar da guardada no histórico.
function lookup(word, fresh = false) {
  state.lastWord = word;
  state.lastFresh = fresh;
  state.canRegen = false;
  state.recent = [word, ...state.recent.filter(w => !sameWord(w, word))];
  const id = ++state.current;

  state.pending = { dict: state.features.dictionary && !isPhrase(word), ai: state.features.ai };
  state.dictData = state.explainEnd = null;
  state.explainText = '';

  for (const e of [$('head'), dict, explainBox]) e.replaceChildren();

  renderRecent();
  finish();
  wails.Events.Emit(ev.lookup, { id, word, lang: state.lang, ...(fresh && { fresh }) });
}

function renderDict(word, data) {
  if (isPhrase(word)) return dict.replaceChildren(el('p', 'note', t('dict.phrase')));

  if (data.error) return dict.replaceChildren(el('h2', 'caps icon', t('dict.title')), alertBox(t('dict.err.' + data.error)));

  if (!data.senses?.length) return dict.replaceChildren(el('p', 'note', t('dict.notFound')));

  const ul = el('ul', 'list');

  for (const d of data.senses) {
    const li = el('li');

    li.append(el('span', 'tag', d.partOfSpeech), d.definition);

    if (d.example) li.append(el('div', 'ex', '“' + d.example + '”'));

    ul.append(li);
  }

  dict.replaceChildren(el('h2', 'caps icon', t('dict.title')), ul);
}

// Monta a busca de uma vez, quando o dicionário e a IA (os que estão ligados) responderam.
function finish() {
  if (loading()) return;

  const { lastWord: word, dictData, explainEnd: end } = state;
  if (end?.notEnglish) {
    // Não é inglês: nada de dicionário nem explicação, e o Go já tirou do histórico.
    const msg = end.language ? t('notEnglish', { word, language: end.language }) : t('notEnglish.plain', { word });

    $('head').replaceChildren(el('p', 'notice', msg));
    state.recent = state.recent.filter(w => !sameWord(w, word));

    return renderRecent();
  }

  const shown = dictData?.word || word;

  $('head').replaceChildren(
    el('span', 'word', shown),
    el('span', 'phon', dictData?.phonetic ?? ''),
    speakButton(shown, dictData?.audio),
    saveButton(word),
  );

  if (state.features.dictionary) renderDict(word, dictData ?? {});

  if (state.features.ai) {
    explainBox.replaceChildren(el('h2', 'caps icon', t('ai.title')), Object.assign(el('div'), { id: 'explain' }));
    renderExplain();

    if (end.error) $('explain').append(alertBox(t('ai.err.' + end.error)));
    else state.canRegen = !!state.explainText.trim();
  }

  renderRecent();
}

// O Go cancela a busca quando o overlay fecha; ao reabrir, ela recomeça.
export function resumeLookup() {
  if (loading()) lookup(state.lastWord, state.lastFresh);
}

// "system" (ou ausente) volta ao color-scheme do CSS, que segue o macOS.
function applyTheme(theme) {
  document.documentElement.style.colorScheme = theme === 'light' || theme === 'dark' ? theme : '';
}

export function applyShown(s) {
  applyTheme(s.theme);
  state.features = { dictionary: s.dictionary, ai: s.ai };
  state.lang = s.lang;
  setUILang(s.uiLang);
  state.recent = s.history ?? [];
  state.vocab = s.vocab ?? [];
  renderRecent();
}

wails.Events.On(ev.dictResult, ({ data }) => {
  if (data.id !== state.current) return;

  state.dictData = data;
  state.pending.dict = false;
  finish();
});

// Os pedaços só se acumulam: a explicação aparece inteira no fim.
wails.Events.On(ev.explainChunk, ({ data }) => {
  if (data.id === state.current) state.explainText += data.text;
});

wails.Events.On(ev.explainEnd, ({ data }) => {
  if (data.id !== state.current) return;

  state.explainEnd = data;
  state.pending.ai = false;
  finish();
});

wails.Events.On(ev.vocab, ({ data }) => {
  state.vocab = data ?? [];

  const b = $('save');
  if (b) b.ariaPressed = saved(state.lastWord);
});

$('regen').addEventListener('click', () => {
  lookup(state.lastWord, true);
  q.focus();
});

q.addEventListener('keydown', e => {
  if (e.key === 'Enter' && q.value.trim()) lookup(q.value.trim());

  if (e.key === 'ArrowDown') {
    e.preventDefault();
    $('recent').querySelector('button')?.focus();
  }
});

q.addEventListener('input', renderRecent);

$('recent').addEventListener('keydown', e => {
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;

  e.preventDefault();

  const buttons = [...$('recent').querySelectorAll('button')],
    i = buttons.indexOf(document.activeElement);
  const next = buttons[i + (e.key === 'ArrowDown' ? 1 : -1)];
  if (next) next.focus();
  else if (e.key === 'ArrowUp') q.focus();
});
