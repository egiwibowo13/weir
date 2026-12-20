import { useState, type ReactNode } from 'react'
import { Button, Chip, ConfirmDialog, Toggle } from '../../../shared/components'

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

interface DeleteButtonProps {
  /** What is deleted, such as "route". Used in the confirmation text. */
  noun: string
  /** What follows from it, shown in the confirmation. */
  consequence: string
  onDelete: () => void
  pending: boolean
  error?: string
}

/** Delete opens a confirmation popup before anything happens. */
export function DeleteButton({ noun, consequence, onDelete, pending, error }: DeleteButtonProps) {
  const [asking, setAsking] = useState(false)
  return (
    <>
      <Button className="mr-auto text-danger" onClick={() => setAsking(true)}>
        Delete
      </Button>
      {asking && (
        <ConfirmDialog
          title={`Delete this ${noun}?`}
          description={consequence}
          confirmLabel={`Delete ${noun}`}
          pending={pending}
          error={error}
          onConfirm={onDelete}
          onClose={() => setAsking(false)}
        />
      )}
    </>
  )
}

export function Footer({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap justify-end gap-2.5">{children}</div>
}
