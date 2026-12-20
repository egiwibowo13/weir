import type { ReactNode } from 'react'
import { cn } from '../cn'
import { Table as TableRoot } from '../ui/table'

interface TableProps {
  /** Names the table for screen readers. */
  label: string
  /** Below this width in pixels the table scrolls sideways. */
  minWidth?: number
  /** Adds a border, for a table inside a card. */
  bordered?: boolean
  /** `<thead>` and `<tbody>`. Header cells need `scope`. */
  children: ReactNode
}

export function Table({ label, minWidth, bordered, children }: TableProps) {
  return (
    // Focusable, so that keyboard users can scroll a wide table.
    <div
      role="region"
      aria-label={label}
      tabIndex={0}
      className={cn('overflow-x-auto [&>[data-slot=table-container]]:overflow-visible', bordered && 'rounded-[10px] border border-line')}
    >
      <TableRoot style={{ minWidth }} aria-label={label}>
        {children}
      </TableRoot>
    </div>
  )
}

export { TableBody, TableCell, TableHead, TableHeader, TableRow } from '../ui/table'
