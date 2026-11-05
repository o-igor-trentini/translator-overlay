import * as wails from "/wails/runtime.js";
import { $ } from "./dom.js";
import { state } from "./state.js";
import { applyShown, renderRecent } from "./lookup.js";
import { t } from "./i18n.js";

// Tela de ajustes na mesma janela, para o painel continuar flutuando sobre apps em tela cheia.
export const form = $("settings");
const err = $("settingsErr");
let settings = null;

// baseURL null esconde o campo; key diz se a chave é pedida.
// Valores com "set." são chaves de tradução; os outros aparecem como estão.
const providers = {
  ollama: { model: "gemma3:4b", baseURL: "http://localhost:11434/v1", key: null, hint: "set.hint.ollama" },
  "openai-compatible": { model: "set.required", baseURL: "set.requiredURL", key: "set.optional", hint: "set.hint.openaiCompatible" },
  openai: { model: "set.required", baseURL: "https://api.openai.com/v1", key: "set.required", hint: "set.hint.paid" },
  anthropic: { model: "claude-haiku-5-5", baseURL: null, key: "set.required", hint: "set.hint.paid" },
};

export function showSettings(on) {
  form.hidden = $("settingsBar").hidden = !on;
  $("q").hidden = document.querySelector("main").hidden = $("lookupBar").hidden = on;
  if (on) {
    err.textContent = "";
    Object.assign($("sClearHistory"), { textContent: t("set.clear"), disabled: false });
    wails.Events.Emit("settings:get");
  } else $("q").focus();
}

function providerHints() {
  const p = providers[$("sProvider").value];
  const tr = v => v?.startsWith("set.") ? t(v) : v ?? "";
  $("sModel").placeholder = tr(p.model);
  $("sBaseURL").placeholder = tr(p.baseURL);
  $("sAPIKey").placeholder = tr(p.key);
  $("rowBaseURL").hidden = !p.baseURL;
  $("rowAPIKey").hidden = !p.key;
  $("providerHint").textContent = t(p.hint);
}

const aiToggled = () => { $("aiOpts").disabled = $("aiGroup").disabled = !$("sAI").checked; };

wails.Events.On("settings", ({ data }) => {
  settings = data;
  const c = data.config;
  $("sShortcut").value = c.shortcut;
  $("sAutostart").checked = data.autostart;
  $("sHistory").value = c.historySize || 10;
  $("sLogLevel").value = c.logLevel || "INFO";
  $("sDictionary").checked = c.dictionary;
  $("sAI").checked = c.aiEnabled;
  form.elements.explainLength.value = c.explainLength;
  form.elements.explainLang.value = c.explainLang;
  form.elements.uiLang.value = c.uiLang;
  $("sProvider").value = c.ai.provider || "ollama";
  $("sModel").value = c.ai.model ?? "";
  $("sBaseURL").value = c.ai.baseURL ?? "";
  $("sAPIKey").value = c.ai.apiKey ?? "";
  providerHints();
  aiToggled();
});
// O Go manda um código; erro sem código traz o texto técnico em detail.
wails.Events.On("settings:error", ({ data }) => {
  err.textContent = data.code ? t("set.err." + data.code) : t("set.err.failed", { detail: data.detail });
});
wails.Events.On("settings:saved", ({ data }) => { applyShown(data); showSettings(false); });

$("sClearHistory").addEventListener("click", () => wails.Events.Emit("history:clear"));
wails.Events.On("history:cleared", () => {
  state.recent = [];
  renderRecent();
  $("sClearHistory").textContent = t("set.cleared");
  $("sClearHistory").disabled = true;
});

$("sProvider").addEventListener("change", providerHints);
$("sAI").addEventListener("change", aiToggled);
form.addEventListener("input", () => { err.textContent = ""; });
$("gear").addEventListener("click", () => showSettings(true));
$("sCancel").addEventListener("click", () => showSettings(false));
form.addEventListener("submit", e => {
  e.preventDefault();
  err.textContent = "";
  if ($("sShortcut").value === "Cmd+Shift+Space") return err.textContent = t("set.siri");
  wails.Events.Emit("settings:save", {
    autostart: $("sAutostart").checked,
    config: {
      ...settings.config,
      shortcut: $("sShortcut").value,
      logLevel: $("sLogLevel").value,
      historySize: Number($("sHistory").value),
      dictionary: $("sDictionary").checked,
      aiEnabled: $("sAI").checked,
      explainLength: form.elements.explainLength.value,
      explainLang: form.elements.explainLang.value,
      uiLang: form.elements.uiLang.value,
      ai: { provider: $("sProvider").value, model: $("sModel").value.trim(), baseURL: $("sBaseURL").value.trim(), apiKey: $("sAPIKey").value.trim() },
    },
  });
});

// Grava a combinação pressionada como acelerador do Wails, ex.: "Option+Space".
const keyName = code =>
  /^Key[A-Z]$/.test(code) ? code.slice(3) :
  /^Digit\d$/.test(code) ? code.slice(5) :
  /^F\d{1,2}$/.test(code) ? code :
  { Space: "Space", Enter: "Enter", Tab: "Tab", ArrowLeft: "Left", ArrowRight: "Right", ArrowUp: "Up", ArrowDown: "Down" }[code];
$("sShortcut").addEventListener("keydown", e => {
  if (e.key === "Escape") return;
  e.preventDefault();
  const key = keyName(e.code);
  const mods = [e.ctrlKey && "Ctrl", e.altKey && "Option", e.metaKey && "Cmd", e.shiftKey && "Shift"].filter(Boolean);
  // Enquanto grava, o campo engole tudo: Cmd+S ou Cmd+, aqui viram atalho, não ação.
  e.stopPropagation();
  if (!key || !mods.length) return;
  $("sShortcut").value = [...mods, key].join("+");
  err.textContent = $("sShortcut").value === "Cmd+Shift+Space" ? t("set.siri") : "";
});
