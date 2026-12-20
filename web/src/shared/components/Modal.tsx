import { Dialog as DialogPrimitive } from 'radix-ui'
import type { ReactNode } from 'react'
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
 * A modal over the parent page, built on the shadcn dialog primitive. Focus
 * stays inside, the page is hidden from screen readers and focus returns
 * on close. Selects and confirmations inside it stack correctly.
 */
export function Modal({
  title,
  subtitle,
  onClose,
  dismiss = 'any',
  children,
  className,
  overlayClassName,
}: ModalProps & { className: string; overlayClassName: string }) {
  return (
    <DialogPrimitive.Root open onOpenChange={(open) => !open && dismiss === 'any' && onClose()}>
      <DialogPrimitive.Portal>
        <DialogPrimitive.Overlay className={cn('fixed inset-0 z-40 data-[state=open]:animate-in data-[state=open]:fade-in-0', overlayClassName)} />
        <DialogPrimitive.Content
          // Only Escape and the close button close it, never a click outside.
          onPointerDownOutside={(event) => event.preventDefault()}
          onInteractOutside={(event) => event.preventDefault()}
          aria-describedby={undefined}
          className={cn(
            'fixed z-40 box-border flex flex-col overflow-y-auto border-0 bg-surface text-ink outline-none',
            className,
          )}
        >
          <div className="flex items-start justify-between gap-3">
            <div className="flex flex-col gap-1">
              <DialogPrimitive.Title className="m-0 text-xl font-semibold">{title}</DialogPrimitive.Title>
              {subtitle && <span className="text-[13px] text-muted">{subtitle}</span>}
            </div>
            <button
              type="button"
              aria-label="Close"
              onClick={() => dismiss !== 'none' && onClose()}
              disabled={dismiss === 'none'}
              className="inline-flex size-10 flex-none items-center justify-center rounded-lg border border-line bg-surface disabled:opacity-60"
            >
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M3 3l10 10M13 3L3 13" stroke="#3A4555" strokeWidth="1.6" strokeLinecap="round" />
              </svg>
            </button>
          </div>
          {children}
        </DialogPrimitive.Content>
      </DialogPrimitive.Portal>
    </DialogPrimitive.Root>
  )
}
