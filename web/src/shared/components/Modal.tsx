import { useId, useLayoutEffect, useRef, type ReactNode } from 'react'
import { cn } from '../cn'

export interface ModalProps {
  title: string
  subtitle?: ReactNode
  /** Called by the close button and the Escape key. Mount the modal only while it is open. */
  onClose: () => void
  /**
   * What may close it: Escape and the close button, only the button, or
   * nothing, such as while a request is running.
   */
  dismiss?: 'any' | 'button' | 'none'
  children: ReactNode
}

/**
 * A native modal dialog over the parent page. The browser keeps the focus
 * inside, hides the page from screen readers and gives the focus back.
 */
export function Modal({ title, subtitle, onClose, dismiss = 'any', children, className }: ModalProps & { className: string }) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()

  useLayoutEffect(() => {
    const dialog = ref.current
    if (!dialog) return
    // jsdom has no showModal.
    if (typeof dialog.showModal === 'function') dialog.showModal()
    else dialog.setAttribute('open', '')
    return () => {
      if (typeof dialog.close === 'function') dialog.close()
    }
  }, [])

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onKeyDown={(event) => {
        // Stops the browser before it asks to close.
        if (event.key === 'Escape' && dismiss !== 'any') event.preventDefault()
      }}
      onCancel={(event) => {
        // The parent decides, by unmounting.
        event.preventDefault()
        if (dismiss === 'any') onClose()
      }}
      onClose={() => {
        // The browser may close it without asking. A late event of an earlier
        // close finds it open again and is ignored.
        if (!ref.current || ref.current.open) return
        if (dismiss === 'any') onClose()
        else ref.current.showModal()
      }}
      className={cn(
        'box-border overflow-y-auto border-0 bg-surface text-ink',
        // Children stack with a gap, only while the dialog is open.
        'open:flex open:flex-col',
        className,
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 id={titleId} className="m-0 text-xl font-semibold">
            {title}
          </h2>
          {subtitle && <span className="text-[13px] text-muted">{subtitle}</span>}
        </div>
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          disabled={dismiss === 'none'}
          className="inline-flex size-10 flex-none items-center justify-center rounded-lg border border-line bg-surface disabled:opacity-60"
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M3 3l10 10M13 3L3 13" stroke="#3A4555" strokeWidth="1.6" strokeLinecap="round" />
          </svg>
        </button>
      </div>
      {children}
    </dialog>
  )
}
