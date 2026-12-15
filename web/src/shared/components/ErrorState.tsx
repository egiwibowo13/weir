import { ApiError } from '../api'
import { Button } from './Button'

interface ErrorStateProps {
  error: unknown
  onRetry?: () => void
}

export function ErrorState({ error, onRetry }: ErrorStateProps) {
  // Other errors are network or code errors, whose text is not written for people.
  const message = error instanceof ApiError ? error.message : 'Weir could not be reached. Check your connection'
  return (
    <div role="alert" className="flex flex-col items-center gap-3 px-6 py-10 text-center">
      <p className="m-0 text-sm text-danger">{message}</p>
      {onRetry && <Button onClick={onRetry}>Try again</Button>}
    </div>
  )
}
