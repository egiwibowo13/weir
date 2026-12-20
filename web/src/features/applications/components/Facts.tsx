import type { ReactNode } from 'react'

/** A short list of labelled values. */
export function Facts({ items }: { items: [label: string, value: ReactNode][] }) {
  return (
    <dl className="m-0 grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2.5 text-[13px]">
      {items.map(([label, value]) => (
        <div key={label} className="contents">
          <dt className="text-muted">{label}</dt>
          <dd className="m-0 min-w-0 break-words text-ink">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

export function Hint({ children }: { children: ReactNode }) {
  return <p className="m-0 text-xs leading-normal text-muted">{children}</p>
}
