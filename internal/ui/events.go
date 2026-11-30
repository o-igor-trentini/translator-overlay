package ui

// Nomes dos eventos entre o Go e o frontend. O frontend/js/events.js repete a
// mesma lista; o TestEventsMatchFrontend falha se as duas divergirem.
const (
	// Frontend → Go.
	evLookup       = "lookup"
	evOverlayHide  = "overlay:hide"
	evSettingsGet  = "settings:get"
	evSettingsSave = "settings:save"
	evHistoryClear = "history:clear"
	evVocabToggle  = "vocab:toggle"
	evVocabExport  = "vocab:export"

	// Go → frontend.
	evOverlayShown   = "overlay:shown"
	evDictResult     = "dict:result"
	evExplainChunk   = "explain:chunk"
	evExplainEnd     = "explain:end"
	evSettings       = "settings"
	evSettingsSaved  = "settings:saved"
	evSettingsError  = "settings:error"
	evHistoryCleared = "history:cleared"
	evVocab          = "vocab"
	evVocabExported  = "vocab:exported"
)
