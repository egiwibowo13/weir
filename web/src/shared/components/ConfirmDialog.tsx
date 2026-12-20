import type { ReactNode } from 'react'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '../ui/alert-dialog'
import { buttonClass } from './Button'

interface ConfirmDialogProps {
  title: string
  description: ReactNode
  /** The destructive button, such as "Delete application". */
  confirmLabel: string
  /** Runs when the person confirms. The dialog stays open until `onClose`. */
  onConfirm: () => void
  onClose: () => void
  pending?: boolean
  /** Server error shown inside the dialog. */
  error?: string
}

/**
 * Every delete asks here first, in a popup over the page. Mount it only while
 * it is open. Cancel has the focus, so Enter never deletes.
 */
export function ConfirmDialog({ title, description, confirmLabel, onConfirm, onClose, pending, error }: ConfirmDialogProps) {
  return (
    <AlertDialog open onOpenChange={(open) => !open && !pending && onClose()}>
      <AlertDialogContent className="gap-5 rounded-2xl border-0 bg-surface p-7 text-ink sm:max-w-[440px]">
        <AlertDialogHeader className="gap-2 text-left">
          <AlertDialogTitle className="text-xl font-semibold">{title}</AlertDialogTitle>
          <AlertDialogDescription className="text-[13px] text-muted">{description}</AlertDialogDescription>
        </AlertDialogHeader>
        {error && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {error}
          </p>
        )}
        <AlertDialogFooter className="gap-2.5">
          <AlertDialogCancel disabled={pending} className={buttonClass('secondary', 'md')}>
            Cancel
          </AlertDialogCancel>
          {/* A plain button, so the dialog stays open while the request runs. */}
          <button type="button" disabled={pending} onClick={onConfirm} className={buttonClass('danger', 'md')}>
            {confirmLabel}
          </button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
