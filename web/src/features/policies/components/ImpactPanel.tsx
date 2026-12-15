import { Button, DecisionChip } from '../../../shared/components'
import { errorMessage } from '../../../shared/api'
import { useImpact } from '../api'

/** Shows what the saved draft would change for the last 24 hours. */
export function ImpactPanel({ hasDraft }: { hasDraft: boolean }) {
  const impact = useImpact()
  const result = impact.data
  return (
    <section aria-labelledby="impact" className="flex min-w-0 flex-col gap-3 rounded-xl border border-line bg-surface p-5">
      <div className="flex flex-col gap-1">
        <h2 id="impact" className="m-0 text-base font-semibold">
          Impact of the draft
        </h2>
        <p className="m-0 text-[13px] text-muted">
          Compares the draft with the active rules on the last 24 hours of requests. It uses stored types and classes, never text.
        </p>
      </div>
      <div>
        <Button onClick={() => impact.mutate()} disabled={!hasDraft || impact.isPending}>
          Check impact
        </Button>
      </div>
      {!hasDraft && <p className="m-0 text-[13px] text-muted">Save a draft to check its impact.</p>}
      {impact.isError && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {errorMessage(impact.error)}
        </p>
      )}
      {result && (
        <div className="flex flex-col gap-2 text-[13px]">
          <p role="status" className="m-0">
            {result.changed === 0
              ? `No decision would change across ${result.evaluated} requests.`
              : `${result.changed} of ${result.evaluated} requests would get a different decision.`}
          </p>
          {result.changes.length > 0 && (
            <ul aria-label="Changes" className="m-0 flex list-none flex-col gap-1 p-0">
              {result.changes.map((change) => (
                <li key={`${change.from}-${change.to}`} className="flex flex-wrap items-center gap-2">
                  <DecisionChip value={change.from} />
                  <span aria-hidden="true">to</span>
                  <DecisionChip value={change.to} />
                  <span className="font-mono text-muted">{change.count}</span>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </section>
  )
}
