import { errorMessage } from '../../../shared/api'
import type { useTestProvider } from '../api'
import { FormError } from './FormParts'

/** The answer of the last connection test. */
export function ConnectionTest({ test }: { test: ReturnType<typeof useTestProvider> }) {
  if (test.isPending) {
    return (
      <p role="status" className="m-0 text-[13px] text-muted">
        Testing connection…
      </p>
    )
  }
  if (test.isError) return <FormError message={errorMessage(test.error)} />
  if (!test.data) return null
  if (!test.data.ok) return <FormError message={test.data.error ?? 'The connection failed'} />
  return (
    <p role="status" className="m-0 text-[13px] text-primary">
      Connection works{test.data.latency_ms != null && `. Answered in ${test.data.latency_ms} ms`}
    </p>
  )
}
