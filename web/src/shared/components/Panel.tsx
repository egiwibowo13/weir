import { useId, type ReactNode } from 'react'
import { cn } from '../cn'

interface PanelProps {
  title: string
  /** A link or a small button, on the right of the title. */
  action?: ReactNode
  /** Removes the padding, for a table that fills the panel. */
  flush?: boolean
  className?: string
  children: ReactNode
}

/** A titled surface with a line under its header, as on the application page. */
export function Panel({ title, action, flush, className, children }: PanelProps) {
  const id = useId()
  return (
    <section aria-labelledby={id} className={cn('min-w-0 rounded-xl border border-line bg-surface', className)}>
      <div className="flex items-center justify-between gap-3 border-b border-line-soft px-5 py-3.5">
        <h2 id={id} className="m-0 text-[15px] font-semibold">
          {title}
        </h2>
        {action}
      </div>
      <div className={cn(!flush && 'flex flex-col gap-3.5 p-5')}>{children}</div>
    </section>
  )
}
