import { describe, expect, it } from 'vitest'
import { diffLines } from './diff'

describe('diffLines', () => {
  it.each([
    ['same text', 'a\nb\n', 'a\nb\n', ['same a', 'same b']],
    ['a changed line', 'a\nb\nc\n', 'a\nx\nc\n', ['same a', 'removed b', 'added x', 'same c']],
    ['an added line', 'a\n', 'a\nb\n', ['same a', 'added b']],
    ['from nothing', '', 'a\n', ['added a']],
    ['to nothing', 'a\n', '', ['removed a']],
  ])('%s', (_, before, after, want) => {
    expect(diffLines(before, after).map((line) => `${line.kind} ${line.text}`)).toEqual(want)
  })
})
