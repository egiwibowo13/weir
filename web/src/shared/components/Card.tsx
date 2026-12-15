import { useId, type ReactNode } from 'react'
import { cn } from '../cn'

interface CardProps {
  title?: string
  /** Shown beside the title. */
  actions?: ReactNode
  /** `none` is for a card that holds only a table. */
  padding?: 'none' | 'md' | 'lg'
  className?: string
  children: ReactNode
  /** Names the section when it has no title. */
  'aria-label'?: string
}

const paddings = { none: '', md: 'p-5', lg: 'p-6' }

export function Card({ title, actions, padding = 'md', className, children, ...aria }: CardProps) {
  const headingId = useId()
  return (
    <section
      aria-labelledby={title ? headingId : undefined}
      aria-label={aria['aria-label']}
      className={cn('flex min-w-0 flex-col gap-3.5 rounded-xl border border-line bg-surface', paddings[padding], className)}
    >
      {(title || actions) && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          {title && (
            <h2 id={headingId} className="m-0 text-base font-semibold">
              {title}
            </h2>
          )}
          {actions}
        </div>
      )}
      {children}
    </section>
  )
}
