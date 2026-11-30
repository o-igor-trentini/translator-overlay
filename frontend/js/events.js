// Nomes dos eventos entre o Go e o frontend; espelho de internal/ui/events.go,
// conferido pelo TestEventsMatchFrontend.
export const ev = Object.freeze({
  // Frontend → Go.
  lookup: 'lookup',
  overlayHide: 'overlay:hide',
  settingsGet: 'settings:get',
  settingsSave: 'settings:save',
  historyClear: 'history:clear',
  vocabToggle: 'vocab:toggle',
  vocabExport: 'vocab:export',

  // Go → frontend.
  overlayShown: 'overlay:shown',
  dictResult: 'dict:result',
  explainChunk: 'explain:chunk',
  explainEnd: 'explain:end',
  settings: 'settings',
  settingsSaved: 'settings:saved',
  settingsError: 'settings:error',
  historyCleared: 'history:cleared',
  vocab: 'vocab',
  vocabExported: 'vocab:exported',
});
