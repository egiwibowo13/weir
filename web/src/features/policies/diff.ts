export interface DiffLine {
  kind: 'same' | 'added' | 'removed'
  text: string
}

const lines = (text: string) => (text === '' ? [] : text.replace(/\n$/, '').split('\n'))

/** A line by line diff of two texts, by the longest common run of lines. */
export function diffLines(before: string, after: string): DiffLine[] {
  const a = lines(before)
  const b = lines(after)
  // common[i][j] is the common length of a[i..] and b[j..].
  const common = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0))
  const at = (i: number, j: number) => common[i]?.[j] ?? 0
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      const row = common[i]
      if (row) row[j] = a[i] === b[j] ? at(i + 1, j + 1) + 1 : Math.max(at(i + 1, j), at(i, j + 1))
    }
  }
  const out: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < a.length && j < b.length) {
    const x = a[i] ?? ''
    const y = b[j] ?? ''
    if (x === y) {
      out.push({ kind: 'same', text: x })
      i++
      j++
    } else if (at(i + 1, j) >= at(i, j + 1)) {
      out.push({ kind: 'removed', text: x })
      i++
    } else {
      out.push({ kind: 'added', text: y })
      j++
    }
  }
  for (; i < a.length; i++) out.push({ kind: 'removed', text: a[i] ?? '' })
  for (; j < b.length; j++) out.push({ kind: 'added', text: b[j] ?? '' })
  return out
}
