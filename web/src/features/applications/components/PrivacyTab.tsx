import { useState } from 'react'
import { Button, Dialog, ModeCards, Panel, modeEffects, modeInfo, type PrivacyMode } from '../../../shared/components'
import { useUpdateApplication, type Application } from '../api'
import { formErrors } from '../format'
import { FormError } from './FormParts'

export function PrivacyTab({ application, startReview }: { application: Application; startReview?: boolean }) {
  const update = useUpdateApplication(application.id)
  const [chosen, setChosen] = useState<PrivacyMode>(application.mode)
  const [reviewing, setReviewing] = useState(Boolean(startReview))
  const changed = chosen !== application.mode
  const error = formErrors(update.error)

  return (
    <Panel title="Privacy mode" className="max-w-[900px]">
      <p className="m-0 text-[13px] text-muted">
        How carefully Weir handles sensitive data for this app. Policies add rules on top.
      </p>
      <ModeCards label="Privacy mode" value={chosen} onChange={setChosen} />
      <div className="flex items-center justify-between gap-3 border-t border-line-soft pt-4">
        <span className="text-xs text-muted">{changed ? 'Not saved yet. Review the change first.' : 'Current mode. No changes.'}</span>
        <Button variant="primary" disabled={!changed} onClick={() => setReviewing(true)}>
          Review change
        </Button>
      </div>
      {reviewing && changed && (
        <SwitchDialog
          application={application}
          mode={chosen}
          pending={update.isPending}
          error={update.isError ? (error.message ?? error.fields.mode ?? 'Privacy mode was not saved') : undefined}
          onConfirm={() => update.mutate({ mode: chosen }, { onSuccess: () => setReviewing(false) })}
          onClose={() => {
            update.reset()
            setReviewing(false)
          }}
        />
      )}
    </Panel>
  )
}

function SwitchDialog({
  application,
  mode,
  pending,
  error,
  onConfirm,
  onClose,
}: {
  application: Application
  mode: PrivacyMode
  pending: boolean
  error?: string
  onConfirm: () => void
  onClose: () => void
}) {
  const effects = modeEffects[mode]
  const rows: [string, string][] = [
    ['Confidential data', effects.confidential],
    ['Restricted data', effects.restricted],
    ['If detection fails', effects.failure],
  ]
  return (
    <Dialog
      title={`Switch to ${modeInfo[mode].name}?`}
      subtitle={`${application.name} · applies to new requests right away`}
      onClose={onClose}
      dismiss={pending ? 'none' : 'any'}
    >
      <div className="flex flex-col rounded-[10px] border border-line">
        {rows.map(([label, text]) => (
          <div key={label} className="flex justify-between gap-3 border-b border-line-soft px-3.5 py-3 text-[13px] last:border-b-0">
            <span>{label}</span>
            <span className="text-right text-secondary">{text}</span>
          </div>
        ))}
      </div>
      {error && <FormError message={error} />}
      <div className="flex justify-end gap-2.5">
        <Button disabled={pending} onClick={onClose}>
          Cancel
        </Button>
        <Button variant="primary" disabled={pending} onClick={onConfirm}>
          Switch mode
        </Button>
      </div>
    </Dialog>
  )
}
