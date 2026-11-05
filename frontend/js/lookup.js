import * as wails from "/wails/runtime.js";
import { $, el, listOf } from "./dom.js";
import { state } from "./state.js";
import { renderExplain } from "./explain.js";

const q = $("q"), dict = $("dict"), explainBox = $("explainBox");

function alertBox(message) {
  const box = el("div", "alert");
  box.setAttribute("role", "status");
  const retry = el("button", "", "Try again");
  retry.addEventListener("click", () => { lookup(state.lastWord); q.focus(); });
  box.append(el("span", "", message), retry);
  return box;
}

function setLang(l) {
  state.lang = l;
  for (const b of document.querySelectorAll("[data-lang]")) b.setAttribute("aria-pressed", b.dataset.lang === l);
}

// Com o campo vazio, a lista do histórico toma o lugar do resultado.
export function renderRecent() {
  const on = !q.value.trim() && state.recent.length > 0;
  const items = state.recent.map(w => {
    const b = el("button", "", w);
    b.type = "button";
    b.addEventListener("click", () => { q.value = w; lookup(w); q.focus(); });
    const li = el("li");
    li.append(b);
    return li;
  });
  $("recent").replaceChildren(...(on ? [el("h2", "", "Recent"), listOf(items)] : []));
  for (const id of ["head", "dict", "explainBox"]) $(id).hidden = on;
}

// fresh pede ao Go uma explicação nova no lugar da guardada no histórico.
function lookup(word, fresh = false) {
  state.lastWord = word;
  state.recent = [word, ...state.recent.filter(w => w.toLowerCase() !== word.toLowerCase())];
  renderRecent();
  const id = ++state.current;
  $("head").replaceChildren(el("span", "word", word), el("span", "phon"));
  dict.replaceChildren(...(state.features.dictionary ? [el("p", "note", "Looking up…")] : []));
  state.explainText = "", state.explainDone = false;
  explainBox.replaceChildren(...(state.features.ai ? [Object.assign(el("div"), { id: "explain" })] : []));
  if (state.features.ai) renderExplain();
  wails.Events.Emit("lookup", { id, word, lang: state.lang, ...(fresh && { fresh }) });
}

export function applyShown(s) {
  state.features = { dictionary: s.dictionary, ai: s.ai };
  setLang(s.lang);
  $("langBar").hidden = !s.ai;
  state.recent = s.history ?? [];
  renderRecent();
}

wails.Events.On("dict:result", ({ data }) => {
  if (data.id !== state.current) return;
  if (data.error) return dict.replaceChildren(el("h2", "", "Dictionary"), alertBox(data.error));
  if (!data.entries?.length) return dict.replaceChildren(el("p", "note", "Not found in the dictionary."));
  const e0 = data.entries[0];
  $("head").querySelector(".word").textContent = e0.word;
  $("head").querySelector(".phon").textContent = e0.phonetic;
  // Até 2 definições por classe e 4 no total: o overlay é para consulta rápida.
  const senses = data.entries.flatMap(e => e.meanings ?? [])
    .flatMap(m => (m.definitions ?? []).slice(0, 2).map(d => ({ pos: m.partOfSpeech, ...d }))).slice(0, 4);
  const ul = el("ul", "list");
  for (const d of senses) {
    const li = el("li");
    li.append(el("span", "tag", d.pos), d.definition);
    if (d.example) li.append(el("div", "ex", "“" + d.example + "”"));
    ul.append(li);
  }
  dict.replaceChildren(el("h2", "", "Dictionary"), ul);
});

wails.Events.On("explain:chunk", ({ data }) => {
  if (data.id !== state.current) return;
  state.explainText += data.text;
  renderExplain();
});

wails.Events.On("explain:end", ({ data }) => {
  if (data.id !== state.current) return;
  state.explainDone = true;
  renderExplain();
  if (data.error) return $("explain").append(el("h2", "", "AI explanation"), alertBox(data.error));
  if (!state.explainText.trim()) return;
  const regen = el("button", "action", "Regenerate");
  regen.addEventListener("click", () => { lookup(state.lastWord, true); q.focus(); });
  $("explain").append(regen);
});

for (const b of document.querySelectorAll("[data-lang]")) b.addEventListener("click", () => {
  setLang(b.dataset.lang);
  wails.Events.Emit("config:lang", b.dataset.lang);
  if (state.lastWord) lookup(state.lastWord);
  q.focus();
});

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
