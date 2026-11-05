import * as wails from "/wails/runtime.js";
import { $ } from "./dom.js";
import { applyShown } from "./lookup.js";
import { form, showSettings } from "./settings.js";
import { setUILang } from "./i18n.js";

const q = $("q");
setUILang("en");

wails.Events.On("overlay:shown", ({ data }) => { applyShown(data); showSettings(false); q.focus(); q.select(); });

addEventListener("keydown", e => {
  if (e.key === "Escape") form.hidden ? wails.Events.Emit("overlay:hide") : showSettings(false);
  if (e.metaKey && e.key === ",") { e.preventDefault(); showSettings(form.hidden); }
  if (e.metaKey && e.key === "s" && !form.hidden) { e.preventDefault(); form.requestSubmit(); }
});
