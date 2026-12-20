import type { ReactNode } from 'react'

/** Labelled values in a grid. Label above, value below. */
export function Facts({ items, columns = 2 }: { items: [label: string, value: ReactNode, wide?: boolean][]; columns?: 2 | 3 }) {
  return (
    <dl className={`m-0 grid gap-x-6 gap-y-4 ${columns === 3 ? 'grid-cols-3' : 'grid-cols-2'}`}>
      {items.map(([label, value, wide]) => (
        <div key={label} className={`flex min-w-0 flex-col gap-1 ${wide ? 'col-span-full' : ''}`}>
          <dt className="text-xs text-muted">{label}</dt>
          <dd className="m-0 min-w-0 break-words text-sm text-ink">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

export function Hint({ children }: { children: ReactNode }) {
  return <p className="m-0 text-xs leading-normal text-muted">{children}</p>
}

/** A small text button, such as Manage or Edit, in a panel header. */
export const panelAction = 'border-0 bg-transparent p-0 font-[inherit] text-[13px] font-medium text-primary hover:text-primary-hover'
