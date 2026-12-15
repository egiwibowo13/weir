// @vitest-environment node
import { fileURLToPath } from 'node:url'
import { ESLint } from 'eslint'
import { describe, expect, it } from 'vitest'

const cwd = fileURLToPath(new URL('..', import.meta.url))
const eslint = new ESLint({ cwd })

async function rules(filePath, code) {
  const [result] = await eslint.lintText(code, { filePath: `${cwd}${filePath}` })
  return result.messages.map((message) => message.ruleId)
}

describe('feature boundaries (plan 4.3)', () => {
  it('rejects an import from another feature', async () => {
    const found = await rules(
      'src/features/applications/api.ts',
      "import { routes } from '../usage/routes'\nexport const x = routes\n",
    )
    expect(found).toEqual(['import/no-restricted-paths'])
  }, 30_000)

  it('rejects shared code that imports a feature', async () => {
    const found = await rules('src/shared/x.ts', "export { routes } from '../features/usage/routes'\n")
    expect(found).toEqual(['import/no-restricted-paths'])
  }, 30_000)

  it('allows a feature to import shared code', async () => {
    const found = await rules(
      'src/features/applications/api.ts',
      "import { paths } from '../../shared/paths'\nexport const x = paths\n",
    )
    expect(found).toEqual([])
  }, 30_000)
})
