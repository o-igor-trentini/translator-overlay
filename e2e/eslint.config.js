import stylistic from '@stylistic/eslint-plugin';

// Só o espaçamento descrito em CONTRIBUTING.md (Formatação); o resto é do Prettier.
const blocks = ['if', 'for', 'while', 'do', 'switch', 'try', 'block-like'];
const decls = ['const', 'let', 'var'];

export default [
  {
    files: ['frontend/js/**/*.js', 'e2e/**/*.js'],
    ignores: ['e2e/node_modules/**'],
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
