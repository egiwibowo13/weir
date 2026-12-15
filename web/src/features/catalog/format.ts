import { ApiError, errorMessage } from '../../shared/api'
import type { Model, Provider, ProviderKind } from './api'

export const kindLabels: Record<ProviderKind, string> = {
  openai: 'OpenAI',
  anthropic: 'Anthropic',
  ollama: 'Ollama',
  openai_compatible: 'OpenAI compatible',
}

/** What the server accepts for provider names and model IDs. */
export const slugHint = 'Lowercase letters, numbers, underscores, dots, colons and dashes. Start with a letter or number'

/** A provider is named after its kind unless it was given another name. */
export function providerName(provider: Pick<Provider, 'slug' | 'kind'>): string {
  return provider.slug === provider.kind ? kindLabels[provider.kind] : provider.slug
}

export const classOptions: { value: Model['max_class']; label: string }[] = [
  { value: 'public', label: 'Up to Public' },
  { value: 'internal', label: 'Up to Internal' },
  { value: 'confidential', label: 'Up to Confidential' },
  { value: 'restricted', label: 'All, including Restricted' },
]

export const classLabel = (value: Model['max_class']) => classOptions.find((option) => option.value === value)!.label

const dateFormat = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
export const formatDate = (value: string) => dateFormat.format(new Date(value))

export const formatSeconds = (ms: number) => `${ms / 1000} s`

/** Reads a timeout such as "30 s" as milliseconds, or undefined. */
export function parseTimeout(value: string): number | undefined {
  const match = /^(\d+(?:\.\d{1,3})?)\s*s?$/i.exec(value.trim())
  if (!match) return undefined
  const ms = Math.round(Number(match[1]) * 1000)
  return ms >= 1 && ms <= 3_600_000 ? ms : undefined
}

export function parseRetries(value: string): number | undefined {
  const text = value.trim()
  return /^\d+$/.test(text) && Number(text) <= 10 ? Number(text) : undefined
}

export const timeoutError = 'Enter seconds, up to 3600'
export const retriesError = 'Enter a number from 0 to 10'

/** Splits a failed save into field errors and a message for the whole form. */
export function formErrors(error: unknown): { fields: Record<string, string>; message?: string } {
  if (!error) return { fields: {} }
  if (error instanceof ApiError && Object.keys(error.fields).length > 0) return { fields: error.fields }
  return { fields: {}, message: errorMessage(error) }
}
