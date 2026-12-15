import { Modal, type ModalProps } from './Modal'

/** Details that slide over the right side of a page, such as Event detail. */
export function Drawer(props: ModalProps) {
  return (
    <Modal
      {...props}
      className="m-0 ml-auto h-dvh max-h-dvh w-full max-w-[520px] gap-5.5 p-7 shadow-[0_0_40px_rgba(15,27,45,0.2)] backdrop:bg-ink/45"
    />
  )
}
