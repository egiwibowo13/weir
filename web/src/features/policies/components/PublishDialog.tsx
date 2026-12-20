import { useEffect, useState, type FormEvent } from 'react'
import { Button, DecisionChip, Dialog, Field } from '../../../shared/components'
import { errorMessage } from '../../../shared/api'
import { useImpact, usePublish, type PolicyVersionDetail } from '../api'

interface PublishDialogProps {
  draft: PolicyVersionDetail
  activeVersion: number | null
  onClose: () => void
  onPublished: (version: number) => void
}

export function PublishDialog({ draft, activeVersion, onClose, onPublished }: PublishDialogProps) {
  const [note, setNote] = useState(draft.note)
  const publish = usePublish()
  const impact = useImpact()
  const { mutate: check } = impact

  // Tested once, on open, so that the choice is made with the numbers in view.
  useEffect(() => check(), [check])

  function submit(event: FormEvent) {
    event.preventDefault()
    publish.mutate(note.trim(), { onSuccess: (version) => onPublished(version.version) })
  }

  const result = impact.data
  return (
    <Dialog title={`Publish version ${draft.version}`} width="lg" onClose={onClose}>
      <form noValidate onSubmit={submit} className="flex flex-col gap-[18px]">
        <p className="m-0 -mt-3 text-[13px] text-muted">
          {activeVersion ? `Version ${activeVersion} is live now. Publishing replaces it for every application.` : 'Nothing is live yet. Publishing turns these policies on for every application.'}
        </p>
        <div className="flex flex-col gap-2 rounded-[10px] border border-local/30 bg-local-soft px-4 py-3.5 text-[13px] text-local">
          <span className="font-semibold">What would change, tested on the last 24 hours of requests</span>
          {impact.isPending && <span role="status">Checking</span>}
          {impact.isError && <span role="alert">The check did not run: {errorMessage(impact.error)}</span>}
          {result && (
            <>
              <span role="status" className="leading-relaxed">
                {result.changed === 0
                  ? `No decision would change across ${result.evaluated} requests.`
                  : `${result.changed} of ${result.evaluated} requests would get a different decision.`}
              </span>
              {result.changes.length > 0 && (
                <ul aria-label="Changes" className="m-0 flex list-none flex-col gap-1 p-0">
                  {result.changes.map((change) => (
                    <li key={`${change.from}-${change.to}`} className="flex flex-wrap items-center gap-2">
                      <DecisionChip value={change.from} />
                      <span aria-hidden="true">to</span>
                      <DecisionChip value={change.to} />
                      <span className="font-mono">{change.count}</span>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}
        </div>
        <Field placeholder="What changed in this version" label="Note for this version" value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
        {publish.isError && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {errorMessage(publish.error)}
          </p>
        )}
        <div className="flex justify-end gap-2.5">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" disabled={publish.isPending}>
            Publish
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
