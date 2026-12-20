import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** Joins class names and resolves Tailwind conflicts, the last one wins. */
export function cn(...names: ClassValue[]): string {
  return twMerge(clsx(names))
}
