import { test, expect } from '@playwright/test';
import { fileURLToPath } from 'node:url';

const frontend = new URL('../frontend/', import.meta.url);
const runtime = fileURLToPath(new URL('./wails-runtime.js', import.meta.url));

// Sem servidor: o Playwright intercepta as requisições e entrega os arquivos do disco.
test.beforeEach(async ({ page }) => {
  await page.route('http://overlay.test/**', route => {
    const { pathname } = new URL(route.request().url());
    if (pathname === '/wails/runtime.js') return route.fulfill({ path: runtime });

    route.fulfill({ path: fileURLToPath(new URL('.' + (pathname === '/' ? '/index.html' : pathname), frontend)) });
  });

  await page.goto('http://overlay.test/');
});

const fire = (page, name, data) => page.evaluate(([n, d]) => window.__wails.fire(n, d), [name, data]);
const emitted = (page, name) => page.evaluate(n => window.__wails.emitted.filter(e => e.name === n).map(e => e.data), name);

const show = (page, shown = {}) => fire(page, 'overlay:shown', { lang: 'pt', dictionary: true, ai: true, ...shown });

async function search(page, word) {
  await page.locator('#q').fill(word);
  await page.locator('#q').press('Enter');
}

const result = {
  word: 'serendipity',
  phonetic: '/ˌsɛɹ.ənˈdɪp.ɪ.ti/',
  senses: [{ partOfSpeech: 'noun', definition: 'A happy accident.', example: 'Pure serendipity.' }],
};

const loading = page => page.getByRole('status').filter({ hasText: 'Looking up…' });
const explainEnd = (page, id, text = '', end = {}) =>
  fire(page, 'explain:chunk', { id, text }).then(() => fire(page, 'explain:end', { id, ...end }));

// Troca o player e a voz do sistema por registros em window.__said.
const stubSpeech = (page, audioFails = false) =>
  page.evaluate(fails => {
    window.__said = [];
    window.Audio = class {
      constructor(src) {
        this.src = src;
      }

      play() {
        window.__said.push({ audio: this.src });

        return fails ? Promise.reject(new Error('offline')) : Promise.resolve();
      }
    };
    window.SpeechSynthesisUtterance = class {
      constructor(text) {
        this.text = text;
      }
    };
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      value: { cancel() {}, speak: u => window.__said.push({ voice: u.text, lang: u.lang }) },
    });
  }, audioFails);

const said = page => page.evaluate(() => window.__said);

test('pronúncia: toca o áudio do dicionário e, sem ele, usa a voz do sistema', async ({ page }) => {
  await show(page);
  await stubSpeech(page);
  await search(page, 'serendipity');
  await fire(page, 'dict:result', { id: 1, ...result, audio: 'https://x/serendipity.mp3' });
  await explainEnd(page, 1, 'MEANING: acaso');

  await page.getByRole('button', { name: 'Play pronunciation' }).click();
  expect(await said(page)).toEqual([{ audio: 'https://x/serendipity.mp3' }]);

  // Frase não passa pelo dicionário: só a voz do sistema.
  await search(page, 'break a leg');
  await explainEnd(page, 2, 'MEANING: boa sorte');
  await page.getByRole('button', { name: 'Play pronunciation' }).click();
  expect((await said(page)).at(-1)).toEqual({ voice: 'break a leg', lang: 'en-US' });
});

test('pronúncia: áudio que falha cai na voz do sistema', async ({ page }) => {
  await show(page);
  await stubSpeech(page, true);
  await search(page, 'serendipity');
  await fire(page, 'dict:result', { id: 1, ...result, audio: 'https://x/serendipity.mp3' });
  await explainEnd(page, 1, 'MEANING: acaso');

  await page.getByRole('button', { name: 'Play pronunciation' }).click();
  await expect.poll(() => said(page)).toEqual([{ audio: 'https://x/serendipity.mp3' }, { voice: 'serendipity', lang: 'en-US' }]);
});

test('busca interrompida ao fechar o overlay recomeça ao reabrir', async ({ page }) => {
  await show(page);
  await search(page, 'serendipity');

  // O Go cancelou a busca no hide e não mandou nada; o overlay reabre.
  await show(page);

  expect(await emitted(page, 'lookup')).toEqual([
    { id: 1, word: 'serendipity', lang: 'pt' },
    { id: 2, word: 'serendipity', lang: 'pt' },
  ]);

  // Busca que já terminou não se repete.
  await fire(page, 'dict:result', { id: 2, ...result });
  await explainEnd(page, 2, 'MEANING: acaso');
  await show(page);
  expect(await emitted(page, 'lookup')).toHaveLength(2);
});

test('busca fica em loading até o dicionário e a IA terminarem e mostra tudo de uma vez', async ({ page }) => {
  await show(page);
  await search(page, 'serendipity');

  expect(await emitted(page, 'lookup')).toEqual([{ id: 1, word: 'serendipity', lang: 'pt' }]);
  await expect(loading(page)).toBeVisible();
  await expect(page.locator('#head')).toBeEmpty();

  await fire(page, 'dict:result', { id: 1, ...result });

  // Pedaços cortam linhas e rótulos no meio, como no streaming real; nada aparece até o fim.
  for (const text of [
    'MEAN',
    'ING: (substantivo, neutro) Um feliz ',
    'acaso.\nEXAMPLE: "What ',
    'serendipity!"\nPHRASE: by serendipity — por acaso',
  ]) {
    await fire(page, 'explain:chunk', { id: 1, text });
  }

  await expect(loading(page)).toBeVisible();
  await expect(page.locator('#dict')).toBeHidden();
  await expect(page.locator('#explainBox')).toBeHidden();

  await fire(page, 'explain:end', { id: 1 });
  await expect(loading(page)).toBeHidden();
  await expect(page.locator('#head .word')).toHaveText('serendipity');
  await expect(page.locator('#head .phon')).toHaveText(result.phonetic);
  await expect(page.locator('#dict')).toContainText('Dictionary');
  await expect(page.locator('#dict .tag')).toHaveText('noun');
  await expect(page.locator('#dict li')).toContainText('A happy accident.');
  await expect(page.locator('#dict .ex')).toHaveText('“Pure serendipity.”');

  const explain = page.locator('#explain');

  await expect(explain.locator('h2')).toHaveText(['Meaning', 'Examples', 'Phrases']);
  await expect(explain.locator('.tag')).toHaveText('substantivo, neutro');
  await expect(explain.locator('li').first()).toHaveText('substantivo, neutroUm feliz acaso.');
  await expect(explain.locator('.ex')).toHaveText('“What serendipity!”');
  await expect(explain.locator('li b')).toHaveText('by serendipity');
});

test('loading espera só o que está ligado', async ({ page }) => {
  await show(page, { dictionary: false });
  await search(page, 'word');
  await expect(loading(page)).toBeVisible();
  await explainEnd(page, 1, 'MEANING: palavra');
  await expect(loading(page)).toBeHidden();
  await expect(page.locator('#explain')).toContainText('palavra');

  await show(page, { ai: false });
  await search(page, 'word');
  await expect(loading(page)).toBeVisible();
  await fire(page, 'dict:result', { id: 2, ...result });
  await expect(loading(page)).toBeHidden();
  await expect(page.locator('#dict li')).toContainText('A happy accident.');
});

test('busca que não é inglês mostra só o aviso e sai dos recentes', async ({ page }) => {
  await show(page, { history: ['run'] });
  await search(page, 'salva');
  await fire(page, 'dict:result', { id: 1, ...result });
  await explainEnd(page, 1, 'NOT_ENGLISH: Portuguese', { notEnglish: true, language: 'Portuguese' });

  await expect(loading(page)).toBeHidden();
  await expect(page.locator('#head')).toHaveText("“salva” isn't English (it looks like Portuguese).");
  await expect(page.locator('#dict')).toBeHidden();
  await expect(page.locator('#explainBox')).toBeHidden();
  await expect(page.locator('footer').getByRole('button', { name: 'Regenerate' })).toBeHidden();

  await page.locator('#q').fill('');
  await expect(page.getByRole('navigation', { name: 'Recent words' }).getByRole('button')).toHaveText(['run']);

  // Sem o idioma, a frase fica sem o parêntese.
  await page.locator('#q').fill('xyz');
  await page.locator('#q').press('Enter');
  await fire(page, 'dict:result', { id: 2, senses: [] });
  await explainEnd(page, 2, '', { notEnglish: true });
  await expect(page.locator('#head')).toHaveText("“xyz” isn't English.");
});

test('explicação: correção de grafia e texto fora do template', async ({ page }) => {
  await show(page, { dictionary: false });
  await search(page, 'serendipty');
  await explainEnd(page, 1, 'CORRECTION: serendipity\nMEANING: acaso feliz\n');
  await expect(page.locator('#explain .note')).toHaveText('Showing results for “serendipity”');

  // Correção igual à palavra buscada é eco do modelo, não aparece.
  await search(page, 'word');
  await explainEnd(page, 2, 'CORRECTION: Word\nMEANING: palavra');
  await expect(page.locator('#explain li')).toHaveText('palavra');
  await expect(page.locator('#explain .note')).toHaveCount(0);

  await search(page, 'word');
  await explainEnd(page, 3, 'Só texto solto.');
  await expect(page.locator('#explain .raw')).toHaveText('Só texto solto.');
});

test('frase não vai ao dicionário e mostra a nota da IA', async ({ page }) => {
  await show(page);
  await search(page, 'make a decision big');
  await expect(loading(page)).toBeVisible();
  await explainEnd(
    page,
    1,
    'CORRECTION: make a big decision\nNOTE: o adjetivo vem antes do substantivo\nMEANING: (collocation, neutral) tomar uma decisão importante\n',
  );

  await expect(page.locator('#dict')).toHaveText('The dictionary only has single words; expressions are explained by the AI.');
  await expect(page.locator('#explain .note')).toHaveText([
    'Showing results for “make a big decision”',
    'o adjetivo vem antes do substantivo',
  ]);
  await expect(page.locator('#explain li .tag')).toHaveText('collocation, neutral');
});

test('respostas de buscas antigas são ignoradas', async ({ page }) => {
  await show(page);
  await search(page, 'old');
  await search(page, 'new');

  await fire(page, 'dict:result', { id: 1, ...result });
  await explainEnd(page, 1, 'MEANING: stale');
  await expect(loading(page)).toBeVisible();

  await fire(page, 'dict:result', { id: 2, senses: [] });
  await explainEnd(page, 2, 'MEANING: novo');
  await expect(page.locator('#explain')).toContainText('novo');
  await expect(page.locator('#explain')).not.toContainText('stale');
});

for (const tt of [
  {
    name: 'erro do dicionário',
    result: { error: 'unavailable' },
    want: 'DictionaryThe dictionary is offline right now. Try again in a few seconds.Try again',
  },
  { name: 'palavra não encontrada', result: { senses: [] }, want: 'Not found in the dictionary.' },
]) {
  test(`dicionário: ${tt.name}`, async ({ page }) => {
    await show(page, { ai: false });
    await search(page, 'xyz');
    await fire(page, 'dict:result', { id: 1, ...tt.result });
    await expect(page.locator('#dict')).toHaveText(tt.want);
  });
}

test('falha da explicação mostra aviso amigável e tenta de novo', async ({ page }) => {
  await show(page, { dictionary: false });
  await search(page, 'word');
  await fire(page, 'explain:end', { id: 1, error: 'unavailable' });
  await expect(page.locator('#explain .alert')).toContainText("Couldn't reach the AI.");

  await page.locator('#explain .alert').getByRole('button', { name: 'Try again' }).click();
  expect(await emitted(page, 'lookup')).toEqual([
    { id: 1, word: 'word', lang: 'pt' },
    { id: 2, word: 'word', lang: 'pt' },
  ]);
  await expect(loading(page)).toBeVisible();
  await expect(page.locator('#explain .alert')).toHaveCount(0);
  await expect(page.getByLabel('Word to look up')).toBeFocused();
});

test('histórico aparece com o campo vazio e busca a palavra', async ({ page }) => {
  await show(page, { history: ['run', 'serendipity'] });
  const recent = page.getByRole('navigation', { name: 'Recent words' });

  await expect(recent.getByRole('button')).toHaveText(['run', 'serendipity']);

  await page.getByLabel('Word to look up').fill('x');
  await expect(recent.getByRole('button')).toHaveCount(0);
  await page.getByLabel('Word to look up').fill('');

  // ↓ sai do campo para a lista; Enter no item busca.
  await page.getByLabel('Word to look up').press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await expect(recent.getByRole('button', { name: 'serendipity' })).toBeFocused();
  await page.keyboard.press('Enter');

  expect(await emitted(page, 'lookup')).toEqual([{ id: 1, word: 'serendipity', lang: 'pt' }]);
  await expect(page.getByLabel('Word to look up')).toHaveValue('serendipity');
  await expect(recent.getByRole('button')).toHaveCount(0);
  await expect(loading(page)).toBeVisible();
});

test('Regenerate fica no rodapé e pede uma explicação nova', async ({ page }) => {
  await show(page, { dictionary: false });
  await search(page, 'word');
  const regen = page.locator('footer').getByRole('button', { name: 'Regenerate' });

  await fire(page, 'explain:chunk', { id: 1, text: 'MEANING: palavra' });
  await expect(regen).toBeHidden();
  await fire(page, 'explain:end', { id: 1 });
  await expect(regen).toBeVisible();
  await expect(page.locator('#explain button')).toHaveCount(0);

  // Com o campo vazio, a lista do histórico toma o lugar do resultado e o botão some.
  await page.locator('#q').fill('');
  await expect(regen).toBeHidden();
  await page.locator('#q').fill('word');

  await regen.click();
  expect(await emitted(page, 'lookup')).toEqual([
    { id: 1, word: 'word', lang: 'pt' },
    { id: 2, word: 'word', lang: 'pt', fresh: true },
  ]);
  await expect(loading(page)).toBeVisible();
  await expect(regen).toBeHidden();
});

test('seções desligadas não aparecem', async ({ page }) => {
  await show(page, { dictionary: false, ai: false });
  await search(page, 'word');
  await expect(page.locator('#dict')).toBeEmpty();
  await expect(page.locator('#explainBox')).toBeEmpty();
});

test('Esc pede para esconder o overlay', async ({ page }) => {
  await page.keyboard.press('Escape');
  expect(await emitted(page, 'overlay:hide')).toHaveLength(1);
});

const settings = {
  autostart: false,
  config: {
    shortcut: 'Option+Space',
    logLevel: 'INFO',
    historySize: 10,
    dictionary: true,
    aiEnabled: true,
    explainLength: 'short',
    explainLang: 'pt',
    uiLang: 'en',
    theme: 'system',
    ai: { provider: 'ollama', model: 'gemma3:4b', baseURL: '', apiKey: '' },
  },
  // Como o Go manda (config.ProviderDefaults, campos vazios omitidos).
  defaults: {
    ollama: { model: 'gemma3:4b', baseURL: 'http://localhost:11434/v1' },
    openai: { baseURL: 'https://api.openai.com/v1' },
    anthropic: { model: 'claude-haiku-5-5' },
  },
};

async function openSettings(page) {
  await page.keyboard.press('Meta+Comma');
  await expect(page.locator('#settings')).toBeVisible();
  expect(await emitted(page, 'settings:get')).toHaveLength(1);
  await fire(page, 'settings', settings);
}

const pane = (page, name) => page.getByRole('navigation', { name: 'Settings sections' }).getByRole('button', { name }).click();
const pickProvider = (page, value) => page.locator(`input[name="provider"][value="${value}"]`).check();

test('ajustes: carrega, edita e salva', async ({ page }) => {
  await openSettings(page);
  await expect(page.getByLabel('Shortcut')).toHaveValue('Option+Space');
  await expect(page.getByLabel('Model')).toHaveValue('gemma3:4b');

  await page.getByLabel('Shortcut').press('Control+Alt+KeyT');
  await page.getByRole('radiogroup', { name: 'Theme' }).getByRole('radio', { name: 'Dark' }).check();
  await expect(page.getByLabel('Log level')).toHaveValue('INFO');
  await page.getByLabel('Log level').selectOption('DEBUG');
  await expect(page.getByLabel('History size')).toHaveValue('10');
  await page.getByLabel('History size').fill('20');

  await pane(page, 'What to show');
  await page.getByRole('radio', { name: 'Long' }).check();

  await pane(page, 'AI provider');
  await pickProvider(page, 'anthropic');
  await expect(page.getByLabel('Model')).toHaveAttribute('placeholder', 'claude-haiku-5-5');
  await page.getByLabel('Model').fill('  claude-haiku-5-5  ');
  await page.getByRole('button', { name: 'Save' }).click();

  expect(await emitted(page, 'settings:save')).toEqual([
    {
      autostart: false,
      config: {
        ...settings.config,
        shortcut: 'Ctrl+Option+T',
        logLevel: 'DEBUG',
        historySize: 20,
        explainLength: 'long',
        theme: 'dark',
        ai: { provider: 'anthropic', model: 'claude-haiku-5-5', baseURL: '', apiKey: '' },
      },
    },
  ]);

  await fire(page, 'settings:saved', { lang: 'pt', dictionary: true, ai: true });
  await expect(page.locator('#settings')).toBeHidden();
  await expect(page.getByLabel('Word to look up')).toBeFocused();
});

test('ajustes: limpar histórico esvazia a lista', async ({ page }) => {
  await show(page, { history: ['run'] });
  await openSettings(page);
  await page.getByRole('button', { name: 'Clear', exact: true }).click();
  expect(await emitted(page, 'history:clear')).toHaveLength(1);

  await fire(page, 'history:cleared');
  await expect(page.getByRole('button', { name: 'Cleared' })).toBeDisabled();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('navigation', { name: 'Recent words' }).getByRole('button')).toHaveCount(0);
});

test('vocabulário: a estrela salva e tira a palavra, seguindo o que o Go confirma', async ({ page }) => {
  await show(page);
  await search(page, 'serendipity');
  await fire(page, 'dict:result', { id: 1, ...result });
  await explainEnd(page, 1, 'MEANING: acaso');

  const star = page.getByRole('button', { name: 'Save to vocabulary' });

  await expect(star).toHaveAttribute('aria-pressed', 'false');
  await star.click();
  expect(await emitted(page, 'vocab:toggle')).toEqual([{ word: 'serendipity', on: true }]);
  await expect(star).toHaveAttribute('aria-pressed', 'false'); // só muda quando o Go confirma

  await fire(page, 'vocab', ['serendipity']);
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  await star.click();
  expect((await emitted(page, 'vocab:toggle')).at(-1)).toEqual({ word: 'serendipity', on: false });
});

test('vocabulário: palavra já salva abre com a estrela marcada', async ({ page }) => {
  await show(page, { vocab: ['Serendipity'] });
  await search(page, 'serendipity');
  await fire(page, 'dict:result', { id: 1, ...result });
  await explainEnd(page, 1, 'MEANING: acaso');
  await expect(page.getByRole('button', { name: 'Save to vocabulary' })).toHaveAttribute('aria-pressed', 'true');
});

test('ajustes: exporta o vocabulário para o Anki', async ({ page }) => {
  await show(page, { vocab: ['run', 'bloke'] });
  await openSettings(page);
  await expect(page.locator('#vocabHint')).toHaveText('Words saved with ★: 2. Exports a file for Anki to Downloads');
  await page.getByRole('button', { name: 'Export' }).click();
  expect(await emitted(page, 'vocab:export')).toHaveLength(1);

  await fire(page, 'vocab:exported', { path: '/Users/me/Downloads/translator-overlay-vocabulary.txt', count: 2 });
  await expect(page.getByRole('button', { name: 'Exported' })).toBeDisabled();
  await expect(page.locator('#vocabHint')).toContainText('/Users/me/Downloads/translator-overlay-vocabulary.txt');
});

test('ajustes: sem vocabulário, exportar fica desligado', async ({ page }) => {
  await show(page);
  await openSettings(page);
  await expect(page.getByRole('button', { name: 'Export' })).toBeDisabled();
});

test('ajustes: erro do Go aparece e o painel continua aberto', async ({ page }) => {
  await openSettings(page);
  await page.getByRole('button', { name: 'Save' }).click();
  await fire(page, 'settings:error', { code: 'noShortcut' });
  await expect(page.getByRole('alert')).toHaveText('Pick a shortcut.');
  await fire(page, 'settings:error', { detail: 'provider "anthropic" needs an API key' });
  await expect(page.getByRole('alert')).toHaveText('Couldn\'t save: provider "anthropic" needs an API key');
  await expect(page.locator('#settings')).toBeVisible();
});

test('ajustes: Cmd+Shift+Space é recusado', async ({ page }) => {
  await openSettings(page);
  await page.getByLabel('Shortcut').press('Meta+Shift+Space');
  await page.getByRole('button', { name: 'Save' }).click();

  await expect(page.getByRole('alert')).toContainText('Siri');
  expect(await emitted(page, 'settings:save')).toEqual([]);
});

test('ajustes: Esc volta para a busca sem esconder o overlay', async ({ page }) => {
  await openSettings(page);
  await page.keyboard.press('Escape');
  await expect(page.locator('#settings')).toBeHidden();
  await expect(page.getByLabel('Word to look up')).toBeFocused();
  expect(await emitted(page, 'overlay:hide')).toEqual([]);
});

test('ajustes: Cmd+S salva', async ({ page }) => {
  await openSettings(page);
  await page.keyboard.press('Meta+KeyS');
  expect(await emitted(page, 'settings:save')).toHaveLength(1);
});

test('ajustes: IA desligada desativa as opções de IA', async ({ page }) => {
  await openSettings(page);
  await pane(page, 'What to show');
  await page.getByLabel('AI explanation').uncheck();
  await expect(page.getByRole('radio', { name: 'Long' })).toBeDisabled();
  await pane(page, 'AI provider');
  await expect(page.locator('input[name="provider"][value="ollama"]')).toBeDisabled();
  await expect(page.getByLabel('Model')).toBeDisabled();
});

// Placeholder vem de settings.defaults; sem padrão, o campo aparece como obrigatório.
for (const tt of [
  { provider: 'ollama', baseURL: 'http://localhost:11434/v1', apiKey: null, model: 'gemma3:4b' },
  { provider: 'openai-compatible', baseURL: 'required, e.g. http://localhost:1234/v1', apiKey: 'optional', model: 'required' },
  { provider: 'openai', baseURL: 'https://api.openai.com/v1', apiKey: 'required', model: 'required' },
  { provider: 'anthropic', baseURL: null, apiKey: 'required', model: 'claude-haiku-5-5' },
]) {
  test(`ajustes: campos visíveis para ${tt.provider}`, async ({ page }) => {
    await openSettings(page);
    await pane(page, 'AI provider');
    await pickProvider(page, tt.provider);
    await expect(page.getByLabel('Model')).toHaveAttribute('placeholder', tt.model);
    await expect(page.getByLabel('Server URL')).toBeVisible({ visible: !!tt.baseURL });

    if (tt.baseURL) await expect(page.getByLabel('Server URL')).toHaveAttribute('placeholder', tt.baseURL);

    const apiKey = page.getByLabel('API key', { exact: true });

    await expect(apiKey).toBeVisible({ visible: !!tt.apiKey });

    if (tt.apiKey) await expect(apiKey).toHaveAttribute('placeholder', tt.apiKey);
  });
}

test('interface em português', async ({ page }) => {
  await show(page, { uiLang: 'pt' });
  await expect(page.getByLabel('Palavra para buscar')).toHaveAttribute('placeholder', 'Digite uma palavra…');
  await expect(page.locator('html')).toHaveAttribute('lang', 'pt');
  await search(page, 'word');
  await expect(page.getByRole('status').filter({ hasText: 'Buscando…' })).toBeVisible();
  await fire(page, 'dict:result', { id: 1, senses: [] });
  await fire(page, 'explain:end', { id: 1, error: 'auth' });
  await expect(page.locator('#explain .alert')).toContainText('A IA recusou a chave de API.');
  await expect(page.getByRole('button', { name: 'Tentar de novo' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Ajustes' })).toHaveText('Ajustes⌘,');
});

test('ajustes: salva o idioma da interface', async ({ page }) => {
  await openSettings(page);
  await page.getByRole('radiogroup', { name: 'Interface language' }).getByRole('radio', { name: 'Português' }).check();
  await page.getByRole('button', { name: 'Save' }).click();
  expect((await emitted(page, 'settings:save'))[0].config.uiLang).toBe('pt');

  await fire(page, 'settings:saved', { lang: 'pt', uiLang: 'pt', dictionary: true, ai: true });
  await expect(page.getByRole('button', { name: 'Ajustes' })).toBeVisible();
});

for (const uiLang of ['en', 'pt'])
  test(`nada passa da largura da janela (${uiLang})`, async ({ page }) => {
    await show(page, { uiLang });
    await openSettings(page);
    const wide = () =>
      page.evaluate(() =>
        [...document.querySelectorAll('body *')]
          .filter(e => e.getBoundingClientRect().right > innerWidth)
          .map(e => e.outerHTML.slice(0, 60)),
      );

    for (const id of ['paneGeneral', 'paneShow']) {
      await page.locator(`#setNav [data-pane="${id}"]`).click();
      expect(await wide(), id).toEqual([]);
    }

    await page.locator('#setNav [data-pane="paneAI"]').click();

    for (const provider of ['ollama', 'openai-compatible', 'openai', 'anthropic']) {
      await pickProvider(page, provider);
      expect(await wide(), provider).toEqual([]);
    }
  });

test('tema: claro e escuro fixam o color-scheme; sistema segue o macOS', async ({ page }) => {
  const scheme = () => page.evaluate(() => document.documentElement.style.colorScheme);

  for (const [theme, want] of [
    ['dark', 'dark'],
    ['light', 'light'],
    ['system', ''],
    [undefined, ''],
  ]) {
    await show(page, { theme });
    expect(await scheme(), String(theme)).toBe(want);
  }
});

test('ajustes: abrem no painel Geral e cada botão troca o painel', async ({ page }) => {
  await openSettings(page);
  await expect(page.locator('#paneGeneral')).toBeVisible();
  await pane(page, 'AI provider');
  await expect(page.locator('#paneAI')).toBeVisible();
  await expect(page.locator('#paneGeneral')).toBeHidden();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Meta+Comma');
  await expect(page.locator('#paneGeneral')).toBeVisible();
});

test('ajustes: campo inválido em outro painel abre esse painel', async ({ page }) => {
  await openSettings(page);
  await page.getByLabel('History size').fill('99');
  await pane(page, 'AI provider');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByLabel('History size')).toBeVisible();
  expect(await emitted(page, 'settings:save')).toEqual([]);
});
