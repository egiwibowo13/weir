import type { ComponentProps } from 'react'
import { cn } from '../cn'

export type ButtonVariant = 'primary' | 'secondary' | 'danger'
export type ButtonSize = 'sm' | 'md' | 'lg'

const variants: Record<ButtonVariant, string> = {
  primary: 'border-primary bg-primary text-white hover:bg-primary-hover hover:text-white font-medium',
  secondary: 'border-input bg-surface text-ink hover:bg-page hover:text-ink',
  danger: 'border-danger bg-danger text-white hover:text-white hover:brightness-90 font-medium',
}

const sizes: Record<ButtonSize, string> = {
  sm: 'h-9 px-3 text-[13px]',
  md: 'h-10 px-4 text-sm',
  lg: 'h-11 px-4 text-sm',
}

/** Classes of a button, also for links that look like one. */
export function buttonClass(variant: ButtonVariant = 'secondary', size: ButtonSize = 'md') {
  return cn(
    'inline-flex items-center justify-center gap-2 rounded-lg border no-underline disabled:cursor-default disabled:opacity-60',
    variants[variant],
    sizes[size],
  )
}

type ButtonProps = ComponentProps<'button'> & { variant?: ButtonVariant; size?: ButtonSize }

export function Button({ variant, size, className, type = 'button', ...props }: ButtonProps) {
  return <button type={type} className={cn(buttonClass(variant, size), className)} {...props} />
}
