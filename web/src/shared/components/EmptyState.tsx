import type { ReactNode } from 'react'

interface EmptyStateProps {
  title: string
  description?: ReactNode
  /** The way forward, such as a button that creates the first item. */
  action?: ReactNode
}

export function EmptyState({ title, description, action }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-10 text-center">
      <h2 className="m-0 text-base font-semibold">{title}</h2>
      {description && <p className="m-0 max-w-[460px] text-sm leading-normal text-muted">{description}</p>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  )
}
