import { cn } from '../cn'
import { Modal, type ModalProps } from './Modal'

/** A centered form or question, such as Create key or Revoke key. */
export function Dialog({ width = 'md', ...props }: ModalProps & { width?: 'md' | 'lg' }) {
  return (
    <Modal
      {...props}
      className={cn(
        'mx-auto mt-20 mb-auto max-h-[calc(100dvh-6rem)] w-[calc(100%-2rem)] gap-5 rounded-2xl p-7',
        'shadow-[0_24px_60px_rgba(15,27,45,0.25)] backdrop:bg-ink/55',
        width === 'lg' ? 'max-w-[600px]' : 'max-w-[560px]',
      )}
    />
  )
}
