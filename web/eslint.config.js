import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import js from '@eslint/js'
import { createTypeScriptImportResolver } from 'eslint-import-resolver-typescript'
import importX from 'eslint-plugin-import-x'
import reactHooks from 'eslint-plugin-react-hooks'
import { defineConfig, globalIgnores } from 'eslint/config'
import globals from 'globals'
import tseslint from 'typescript-eslint'

const root = fileURLToPath(new URL('.', import.meta.url))
const features = readdirSync(new URL('./src/features', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)

// Plan 4.3: features never import from other features, only from shared.
const zones = [
  ...features.map((feature) => ({
    target: `./src/features/${feature}`,
    from: './src/features',
    except: [`./${feature}`],
    message: 'Features must not import from other features. Move shared code to src/shared.',
  })),
  { target: './src/features', from: './src/app', message: 'Features must not import from app.' },
  { target: './src/shared', from: './src/features', message: 'Shared code must not import features.' },
  { target: './src/shared', from: './src/app', message: 'Shared code must not import app.' },
]

export default defineConfig([
  globalIgnores(['src/api/schema.d.ts', 'src/shared/ui']),
  js.configs.recommended,
  tseslint.configs.recommended,
  reactHooks.configs.flat.recommended,
  {
    files: ['**/*.{ts,tsx,js,mjs}'],
    languageOptions: { globals: { ...globals.browser, ...globals.node } },
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    plugins: { import: importX },
    settings: {
      'import-x/resolver-next': [createTypeScriptImportResolver({ project: `${root}tsconfig.json` })],
    },
    rules: {
      'import/no-restricted-paths': ['error', { basePath: root, zones }],
      // An import that does not resolve would slip past the rule above.
      'import/no-unresolved': ['error', { ignore: ['^@fontsource/', '\\.css$'] }],
    },
  },
])
