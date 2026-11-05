import * as wails from "/wails/runtime.js";
import { ev } from "./events.js";
import { $ } from "./dom.js";
import { state } from "./state.js";
import { applyShown, renderRecent } from "./lookup.js";
import { t } from "./i18n.js";

// Tela de ajustes na mesma janela, para o painel continuar flutuando sobre apps em tela cheia.
export const form = $("settings");
const err = $("settingsErr");
let settings = null;

// O macOS 27 usa este atalho para a Siri, e o Wails não consegue registrá-lo.
const siriShortcut = "Cmd+Shift+Space";

// Chaves iguais às de config.Provider no Go. baseURL false esconde o campo; key
// null esconde a chave, senão diz se ela é pedida. Modelo e URL padrão vêm do Go
// (settings.defaults); sem padrão, o campo é obrigatório.
const providers = {
  ollama: { baseURL: true, key: null, hint: "set.hint.ollama" },
  "openai-compatible": { baseURL: true, key: "set.optional", hint: "set.hint.openaiCompatible" },
  openai: { baseURL: true, key: "set.required", hint: "set.hint.paid" },
  anthropic: { baseURL: false, key: "set.required", hint: "set.hint.paid" },
};

export function showSettings(on) {
  form.hidden = $("settingsBar").hidden = !on;
  $("q").hidden = document.querySelector("main").hidden = $("lookupBar").hidden = on;
  if (on) {
    err.textContent = "";
    Object.assign($("sClearHistory"), { textContent: t("set.clear"), disabled: false });
    wails.Events.Emit(ev.settingsGet);
  } else $("q").focus();
}

function providerHints() {
  const name = $("sProvider").value, p = providers[name], def = settings?.defaults?.[name] ?? {};
  $("sModel").placeholder = def.model ?? t("set.required");
  $("sBaseURL").placeholder = def.baseURL ?? t("set.requiredURL");
  $("sAPIKey").placeholder = p.key ? t(p.key) : "";
  $("rowBaseURL").hidden = !p.baseURL;
  $("rowAPIKey").hidden = !p.key;
  $("providerHint").textContent = t(p.hint);
}

const aiToggled = () => { $("aiOpts").disabled = $("aiGroup").disabled = !$("sAI").checked; };

wails.Events.On(ev.settings, ({ data }) => {
  settings = data;
  const c = data.config;
  $("sShortcut").value = c.shortcut;
  $("sAutostart").checked = data.autostart;
  $("sHistory").value = c.historySize;
  $("sLogLevel").value = c.logLevel;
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
wails.Events.On(ev.settingsError, ({ data }) => {
  err.textContent = data.code ? t("set.err." + data.code) : t("set.err.failed", { detail: data.detail });
});
wails.Events.On(ev.settingsSaved, ({ data }) => { applyShown(data); showSettings(false); });

$("sClearHistory").addEventListener("click", () => wails.Events.Emit(ev.historyClear));
wails.Events.On(ev.historyCleared, () => {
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
  if ($("sShortcut").value === siriShortcut) return err.textContent = t("set.siri");
  wails.Events.Emit(ev.settingsSave, {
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
  err.textContent = $("sShortcut").value === siriShortcut ? t("set.siri") : "";
});
