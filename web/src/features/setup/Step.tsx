import type { ReactNode } from 'react'
import { errorMessage } from '../../shared/api'

export function StepHeading({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      {/* Takes focus when the step changes. */}
      <h1 tabIndex={-1} className="m-0 text-2xl font-semibold outline-none">
        {title}
      </h1>
      <p className="m-0 text-sm text-muted">{children}</p>
    </div>
  )
}

export function StepError({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <p role="alert" className="m-0 text-[13px] text-danger">
      {errorMessage(error)}
    </p>
  )
}

/** The buttons under a step: the way back on the left, the way on on the right. */
export function StepFooter({ start, children }: { start?: ReactNode; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2.5 border-t border-line-soft pt-[18px]">
      {start}
      <div className="ml-auto flex">{children}</div>
    </div>
  )
}
