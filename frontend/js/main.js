import * as wails from '/wails/runtime.js';
import { ev } from './events.js';
import { $ } from './dom.js';
import { applyShown, resumeLookup } from './lookup.js';
import { form, showSettings } from './settings.js';
import { setUILang } from './i18n.js';

const q = $('q');

setUILang('en');

wails.Events.On(ev.overlayShown, ({ data }) => {
  applyShown(data);
  resumeLookup();
  showSettings(false);
  q.focus();
  q.select();
});

addEventListener('keydown', e => {
  if (e.key === 'Escape') {
    if (form.hidden) wails.Events.Emit(ev.overlayHide);
    else showSettings(false);
  }

  if (e.metaKey && e.key === ',') {
    e.preventDefault();
    showSettings(form.hidden);
  }

  if (e.metaKey && e.key === 's' && !form.hidden) {
    e.preventDefault();
    form.requestSubmit();
  }
});
