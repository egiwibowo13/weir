import { useEffect, useState } from 'react'

/** The value once it has not changed for a while, so that typing sends one request. */
export function useDebounced<T>(value: T, ms: number) {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), ms)
    return () => clearTimeout(timer)
  }, [value, ms])
  // Clearing applies at once, and the old text does not come back after it.
  if (value === '' && settled !== value) setSettled(value)
  return value === '' ? value : settled
}
