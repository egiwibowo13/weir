import { cn } from '../cn'
import { Modal, type ModalProps } from './Modal'

/** A centered form or question, such as Create key or Revoke key. */
export function Dialog({ width = 'md', ...props }: ModalProps & { width?: 'md' | 'lg' }) {
  return (
    <Modal
      {...props}
      overlayClassName="bg-ink/55"
      className={cn(
        'top-20 left-1/2 max-h-[calc(100dvh-6rem)] w-[calc(100%-2rem)] -translate-x-1/2 gap-5 rounded-2xl p-7',
        'shadow-[0_24px_60px_rgba(15,27,45,0.25)]',
        width === 'lg' ? 'max-w-[600px]' : 'max-w-[560px]',
      )}
    />
  )
}
