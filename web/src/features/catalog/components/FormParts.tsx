import { useState, type ReactNode } from 'react'
import { Button, Chip, Toggle } from '../../../shared/components'

export function FormError({ message }: { message: string }) {
  return (
    <p role="alert" className="m-0 text-[13px] text-danger">
      {message}
    </p>
  )
}

export function ManagedChip() {
  return <Chip>Set in weir.yaml</Chip>
}

export function ManagedNote() {
  return (
    <p className="m-0 flex flex-wrap items-center gap-2 text-[13px] text-muted">
      <ManagedChip />
      Change the file to edit it.
    </p>
  )
}

export function EnabledField({ checked, onChange }: { checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <div className="flex items-center gap-3 text-[13px] font-medium">
      <Toggle label="Enabled" checked={checked} onChange={onChange} />
      <span aria-hidden="true">Enabled</span>
    </div>
  )
}

/** Delete asks once more before it happens. */
export function DeleteButton({ onDelete, pending }: { onDelete: () => void; pending: boolean }) {
  const [asked, setAsked] = useState(false)
  return (
    <Button
      className="mr-auto text-danger"
      disabled={pending}
      onClick={() => {
        if (asked) onDelete()
        setAsked(!asked)
      }}
    >
      {asked ? 'Confirm delete' : 'Delete'}
    </Button>
  )
}

export function Footer({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap justify-end gap-2.5">{children}</div>
}
