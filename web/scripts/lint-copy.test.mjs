// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { findCopyIssues } from './lint-copy.mjs'

const texts = (source) => findCopyIssues('page.tsx', source).map((issue) => issue.text)

describe('findCopyIssues', () => {
  it('finds hyphens in JSX text, props and rendered strings', () => {
    expect(texts('const a = <p>Sign-in</p>')).toEqual(['Sign-in'])
    expect(texts('const a = <Field label="E-mail" />')).toEqual(['E-mail'])
    expect(texts('const a = <Confirm confirmLabel="Re-try" dialogTitle="Sign-out" />')).toEqual(['Re-try', 'Sign-out'])
    expect(texts("const a = { emptyText: 'Check-in' }")).toEqual(['Check-in'])
    expect(texts("const a = <p>{ok ? 'all-good' : 'no'}</p>")).toEqual(['all-good'])
    expect(texts("const a = { label: 'Two-step' }")).toEqual(['Two-step'])
    expect(texts('const a = <p>{`${count} re-tries`}</p>')).toEqual(['re-tries'])
    expect(texts("const help = 'Uses a built-in list'")).toEqual(['Uses a built-in list'])
    expect(texts('const a = <p>Wait — done</p>')).toEqual(['Wait — done'])
  })

  it('ignores code', () => {
    const source = `
      import x from './a-b'
      type T = 'a-b'
      const a = <div className="flex-wrap" aria-hidden="true" data-id="x-y">{format('yyyy-MM-dd')}</div>
      const b = <p className={cn('text-sm', ok && 'font-medium')}>Fine</p>
      const c = { queryKey: ['gateway-health'], header: 'X-CSRF-Token' }
    `
    expect(texts(source)).toEqual([])
  })
})
