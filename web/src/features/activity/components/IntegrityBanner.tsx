import { Button } from '../../../shared/components'
import { useVerify } from '../api'

const count = new Intl.NumberFormat('en-US')

function Shield({ color, mark }: { color: string; mark: 'check' | 'cross' | 'none' }) {
  return (
    <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true" className="shrink-0">
      <path d="M10 2l6 2.5v5c0 4-2.7 6.8-6 8.5-3.3-1.7-6-4.5-6-8.5v-5L10 2z" stroke={color} strokeWidth="1.6" strokeLinejoin="round" />
      {mark === 'check' && <path d="M7 10l2 2 4-4" stroke={color} strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />}
      {mark === 'cross' && <path d="M8 8l4 4M12 8l-4 4" stroke={color} strokeWidth="1.6" strokeLinecap="round" />}
    </svg>
  )
}

/** Runs the chain check when Activity opens and again on request. */
export function IntegrityBanner() {
  const verify = useVerify()
  const result = verify.data
  const checking = verify.isPending || verify.isFetching
  const again = (
    <Button size="sm" disabled={checking} onClick={() => void verify.refetch()}>
      Verify again
    </Button>
  )

  if (checking && !result) {
    return (
      <div role="status" className="flex items-center gap-2.5 rounded-xl border border-line bg-surface px-4 py-3.5">
        <Shield color="#5B6576" mark="none" />
        <span className="text-sm text-secondary">
          <strong className="font-semibold">Log integrity.</strong> Checking.
        </span>
      </div>
    )
  }

  if (!result) {
    return (
      <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-line bg-surface px-4 py-3.5">
        <span className="flex items-center gap-2.5 text-sm text-secondary">
          <Shield color="#5B6576" mark="none" />
          <span>
            <strong className="font-semibold">Log integrity.</strong> The check could not run.
          </span>
        </span>
        {again}
      </div>
    )
  }

  if (!result.ok) {
    return (
      <div role="alert" className="flex items-center justify-between gap-3 rounded-xl border border-danger bg-danger-soft px-4 py-3.5">
        <span className="flex items-center gap-2.5 text-sm text-danger">
          <Shield color="#B42318" mark="cross" />
          <span>
            <strong className="font-semibold">Log integrity check failed.</strong>{' '}
            {result.first_bad_seq !== null
              ? `The chain breaks at event ${count.format(result.first_bad_seq)}.`
              : 'The chain does not match.'}
          </span>
        </span>
        {again}
      </div>
    )
  }

  return (
    <div role="status" className="flex items-center justify-between gap-3 rounded-xl border border-primary-line bg-primary-tint px-4 py-3.5">
      <span className="flex items-center gap-2.5 text-sm text-primary-hover">
        <Shield color="#0B6E6E" mark="check" />
        <span>
          <strong className="font-semibold">Log integrity verified.</strong> {count.format(result.checked)}{' '}
          {result.checked === 1 ? 'event' : 'events'} checked, chain unbroken.
        </span>
      </span>
      {again}
    </div>
  )
}
