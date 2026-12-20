import { Link } from 'react-router'
import { Chip, Panel, modeEffects, modeInfo, type PrivacyMode } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { Application } from '../api'
import { panelAction } from './Facts'

/** What the current mode does to each class of data. */
export function PrivacyPanel({ application, onChange }: { application: Application; onChange: () => void }) {
  const mode: PrivacyMode = application.mode
  const info = modeInfo[mode]
  const Icon = info.icon
  const effects = modeEffects[mode]
  return (
    <Panel
      title="Privacy"
      action={
        <button type="button" onClick={onChange} className={panelAction}>
          Change mode
        </button>
      }
    >
      <div className="flex items-center gap-3">
        <span aria-hidden="true" className="inline-flex size-9 flex-none items-center justify-center rounded-[10px] bg-ink text-white">
          <Icon className="size-4" aria-hidden />
        </span>
        <div className="flex flex-col gap-0.5">
          <span className="text-sm font-semibold">{info.name}</span>
          <span className="text-[13px] text-muted">{info.tagline}</span>
        </div>
      </div>
      <div className="flex flex-col rounded-[10px] border border-line-soft">
        <div className="flex justify-between gap-3 border-b border-line-soft px-3.5 py-2.5 text-[13px]">
          <span className="inline-flex items-center gap-2">
            <Chip tone="teal">Public</Chip>and Internal
          </span>
          <span className="text-secondary">{mode === 'monitor' ? 'Logged, not changed' : 'Sent as is'}</span>
        </div>
        <div className="flex justify-between gap-3 border-b border-line-soft px-3.5 py-2.5 text-[13px]">
          <Chip tone="amber">Confidential</Chip>
          <span className="text-right text-secondary">{effects.confidential}</span>
        </div>
        <div className="flex justify-between gap-3 px-3.5 py-2.5 text-[13px]">
          <Chip tone="red">Restricted</Chip>
          <span className="text-right text-secondary">{effects.restricted}</span>
        </div>
      </div>
      <span className="text-xs text-muted">
        Policies add rules on top of the mode. <Link to={paths.policies}>View policies</Link>
      </span>
    </Panel>
  )
}
