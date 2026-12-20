import { Toaster as Sonner, type ToasterProps } from 'sonner'

export function Toaster(props: ToasterProps) {
  return (
    <Sonner
      position="bottom-right"
      closeButton
      toastOptions={{
        classNames: {
          toast: '!rounded-xl !border-line !bg-white !text-ink !shadow-lg !font-sans',
          error: '!text-danger',
        },
      }}
      {...props}
    />
  )
}
