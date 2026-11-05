import js from '@eslint/js';
import stylistic from '@stylistic/eslint-plugin';
import globals from 'globals';

// Regras recomendadas do ESLint mais o espaçamento descrito em CONTRIBUTING.md (Formatação); o resto é do Prettier.
const blocks = ['if', 'for', 'while', 'do', 'switch', 'try', 'block-like'];
const decls = ['const', 'let', 'var'];

export default [
  { ignores: ['e2e/node_modules/**', 'e2e/test-results/**', 'e2e/playwright-report/**'] },
  js.configs.recommended,
  { files: ['frontend/js/**/*.js', 'e2e/wails-runtime.js'], languageOptions: { globals: globals.browser } },
  // Os testes rodam no Node, mas o que vai em page.evaluate roda na página.
  { files: ['e2e/*.spec.js', 'e2e/*.config.js'], languageOptions: { globals: { ...globals.node, ...globals.browser } } },
  {
    files: ['frontend/js/**/*.js', 'e2e/**/*.js'],
    plugins: { '@stylistic': stylistic },
    rules: {
      // Regras posteriores vencem as anteriores quando as duas casam.
      '@stylistic/padding-line-between-statements': [
        'error',
        { blankLine: 'always', prev: '*', next: blocks },
        { blankLine: 'always', prev: blocks, next: '*' },
        { blankLine: 'always', prev: decls, next: '*' },
        { blankLine: 'any', prev: decls, next: decls },
        // A variável usada pelo bloco fica colada nele.
        { blankLine: 'any', prev: decls, next: blocks },
      ],
    },
  },
];
