// ESLint (D69). `make lint` ve web-check hook'u calistirir.
// Mimari kural (CLAUDE.md "Frontend"): component ve view'lar API'yi dogrudan
// cagirmaz; cagrilar Pinia store'larindan, store'lar da api/client.ts'teki
// apiFetch uzerinden yapilir. Asagidaki no-restricted-* kurallari bunu zorlar.
import js from '@eslint/js'
import globals from 'globals'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'

const apiBoundaryMessage =
  "Component/view API'yi dogrudan cagirmaz; bir Pinia store'u uzerinden cagir (CLAUDE.md Frontend)."

export default tseslint.config(
  { ignores: ['dist/**', 'node_modules/**', 'test-results/**', 'playwright-report/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    files: ['**/*.vue'],
    languageOptions: { parserOptions: { parser: tseslint.parser } },
  },
  {
    languageOptions: { globals: { ...globals.browser } },
    rules: {
      // Bicim kurallari kapali: projede Prettier yok, mevcut bicim korunur.
      'vue/max-attributes-per-line': 'off',
      'vue/singleline-html-element-content-newline': 'off',
      'vue/multiline-html-element-content-newline': 'off',
      'vue/html-self-closing': 'off',
      'vue/html-indent': 'off',
      'vue/html-closing-bracket-newline': 'off',
      'vue/first-attribute-linebreak': 'off',
      'vue/attributes-order': 'off',
      '@typescript-eslint/no-unused-vars': ['error', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
    },
  },
  {
    // Testler disindaki component ve view'lar.
    files: ['src/components/**/*.vue', 'src/components/**/*.ts', 'src/views/**/*.vue', 'src/views/**/*.ts', 'src/App.vue'],
    ignores: ['**/*.test.ts'],
    rules: {
      'no-restricted-imports': ['error', {
        patterns: [{
          group: ['**/api/*', '@/api/*'],
          // ApiError yalnizca hata tipini ayirt etmek icin (instanceof) kullanilir.
          allowImportNames: ['ApiError'],
          message: apiBoundaryMessage,
        }],
      }],
      'no-restricted-globals': ['error',
        { name: 'fetch', message: apiBoundaryMessage },
        { name: 'EventSource', message: apiBoundaryMessage },
        { name: 'XMLHttpRequest', message: apiBoundaryMessage },
      ],
    },
  },
  {
    files: ['e2e/**/*.ts', 'playwright.config.ts', 'vite.config.ts', 'eslint.config.js'],
    languageOptions: { globals: { ...globals.node } },
  },
)
