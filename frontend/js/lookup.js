import * as wails from "/wails/runtime.js";
import { ev } from "./events.js";
import { $, el, listOf } from "./dom.js";
import { state } from "./state.js";
import { renderExplain } from "./explain.js";
import { t, setUILang } from "./i18n.js";

const q = $("q"), dict = $("dict"), explainBox = $("explainBox");

function alertBox(message) {
  const box = el("div", "alert");
  box.setAttribute("role", "status");
  const retry = el("button", "", t("retry"));
  retry.addEventListener("click", () => { lookup(state.lastWord); q.focus(); });
  box.append(el("span", "", message), retry);
  return box;
}

// Com o campo vazio, a lista do histórico toma o lugar do resultado.
export function renderRecent() {
  const on = !q.value.trim() && state.recent.length > 0;
  const items = state.recent.map(w => {
    const b = el("button", "icon", w);
    b.type = "button";
    b.addEventListener("click", () => { q.value = w; lookup(w); q.focus(); });
    const li = el("li");
    li.append(b);
    return li;
  });
  $("recent").replaceChildren(...(on ? [el("h2", "caps", t("recent.title")), listOf(items)] : []));
  for (const id of ["head", "dict", "explainBox"]) $(id).hidden = on;
  $("regen").hidden = on || !state.canRegen;
}

// fresh pede ao Go uma explicação nova no lugar da guardada no histórico.
function lookup(word, fresh = false) {
  state.lastWord = word;
  state.canRegen = false;
  state.recent = [word, ...state.recent.filter(w => w.toLowerCase() !== word.toLowerCase())];
  renderRecent();
  const id = ++state.current;
  $("head").replaceChildren(el("span", "word", word), el("span", "phon"));
  // Mesma regra de lookup.IsPhrase no Go: frase não vai ao dicionário.
  const phrase = /\s/.test(word);
  dict.replaceChildren(...(state.features.dictionary ? [el("p", "note", t(phrase ? "dict.phrase" : "dict.loading"))] : []));
  state.explainText = "", state.explainDone = false;
  explainBox.replaceChildren(...(state.features.ai ? [el("h2", "caps icon", t("ai.title")), Object.assign(el("div"), { id: "explain" })] : []));
  if (state.features.ai) renderExplain();
  wails.Events.Emit(ev.lookup, { id, word, lang: state.lang, ...(fresh && { fresh }) });
}

// "system" (ou ausente) volta ao color-scheme do CSS, que segue o macOS.
function applyTheme(theme) {
  document.documentElement.style.colorScheme = theme === "light" || theme === "dark" ? theme : "";
}

export function applyShown(s) {
  applyTheme(s.theme);
  state.features = { dictionary: s.dictionary, ai: s.ai };
  state.lang = s.lang;
  setUILang(s.uiLang);
  state.recent = s.history ?? [];
  renderRecent();
}

wails.Events.On(ev.dictResult, ({ data }) => {
  if (data.id !== state.current) return;
  if (data.error) return dict.replaceChildren(el("h2", "caps icon", t("dict.title")), alertBox(t("dict.err." + data.error)));
  if (!data.senses?.length) return dict.replaceChildren(el("p", "note", t("dict.notFound")));
  $("head").querySelector(".word").textContent = data.word;
  $("head").querySelector(".phon").textContent = data.phonetic ?? "";
  const ul = el("ul", "list");
  for (const d of data.senses) {
    const li = el("li");
    li.append(el("span", "tag", d.partOfSpeech), d.definition);
    if (d.example) li.append(el("div", "ex", "“" + d.example + "”"));
    ul.append(li);
  }
  dict.replaceChildren(el("h2", "caps icon", t("dict.title")), ul);
});

wails.Events.On(ev.explainChunk, ({ data }) => {
  if (data.id !== state.current) return;
  state.explainText += data.text;
  renderExplain();
});

wails.Events.On(ev.explainEnd, ({ data }) => {
  if (data.id !== state.current) return;
  state.explainDone = true;
  renderExplain();
  if (data.error) return $("explain").append(alertBox(t("ai.err." + data.error)));
  state.canRegen = !!state.explainText.trim();
  renderRecent();
});

$("regen").addEventListener("click", () => { lookup(state.lastWord, true); q.focus(); });

q.addEventListener("keydown", e => {
  if (e.key === "Enter" && q.value.trim()) lookup(q.value.trim());
  if (e.key === "ArrowDown") { e.preventDefault(); $("recent").querySelector("button")?.focus(); }
});
q.addEventListener("input", renderRecent);
$("recent").addEventListener("keydown", e => {
  if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
  e.preventDefault();
  const buttons = [...$("recent").querySelectorAll("button")], i = buttons.indexOf(document.activeElement);
  const next = buttons[i + (e.key === "ArrowDown" ? 1 : -1)];
  next ? next.focus() : e.key === "ArrowUp" && q.focus();
});
