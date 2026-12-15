import { Button, EmptyState } from '../shared/components'

/** Shown when a page fails to render. */
export function PageError() {
  return (
    <EmptyState
      title="Something went wrong"
      description="Reload the page to try again"
      action={<Button onClick={() => window.location.reload()}>Reload</Button>}
    />
  )
}
