import { useId, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { Button, Drawer, ErrorState, Loading, buttonClass } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useEvent, useVerify, type EventDetail } from '../api'
import {
  actionText,
  dataClassNames,
  decisionNames,
  detectionName,
  duration,
  fullTime,
  modeNames,
  reasons,
  shortHash,
  words,
} from '../format'

const classColors = {
  public: 'text-primary',
  internal: 'text-secondary',
  confidential: 'text-warning',
  restricted: 'text-danger',
} as const

function heading(event: EventDetail | undefined) {
  if (!event) return 'Event'
  if (event.kind === 'admin') return 'Admin change'
  return event.decision ? decisionNames[event.decision] : 'Request'
}

function subtitle(event: EventDetail) {
  const who = event.kind === 'admin' ? event.admin : event.application
  return who ? `${fullTime(event.ts)} · ${who}` : fullTime(event.ts)
}

export function EventDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const query = useEvent(id)
  const event = query.data
  return (
    <Drawer title={heading(event)} subtitle={event && subtitle(event)} onClose={onClose}>
      {query.isPending ? (
        <Loading />
      ) : !event ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : (
        <Details event={event} />
      )}
    </Drawer>
  )
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <dt className="text-muted">{label}</dt>
      <dd className="m-0 break-words">{children}</dd>
    </div>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="flex flex-col gap-2.5">
      <h3 id={id} className="m-0 text-sm font-semibold">
        {title}
      </h3>
      {children}
    </section>
  )
}

function RequestDetails({ event }: { event: EventDetail }) {
  const tokens =
    event.tokens_in === null && event.tokens_out === null ? 'None' : `${event.tokens_in ?? 0} / ${event.tokens_out ?? 0}`
  const found = [...event.detections, ...event.output_detections.map((item) => ({ ...item, output: true }))]
  return (
    <>
      <dl className="m-0 grid grid-cols-2 gap-x-5 gap-y-3.5 text-[13px]">
        <Fact label="Data class">
          {event.data_class ? (
            <span className={`font-semibold ${classColors[event.data_class]}`}>{dataClassNames[event.data_class]}</span>
          ) : (
            'None'
          )}
        </Fact>
        <Fact label="Privacy mode">
          <span className="font-medium">{event.mode ? modeNames[event.mode] : 'None'}</span>
        </Fact>
        <Fact label="API key">
          <span className="font-mono">{event.api_key ?? 'None'}</span>
        </Fact>
        <Fact label="End user">
          <span className="font-mono">
            {event.end_user_hash ? `hashed ${shortHash(event.end_user_hash, 4, 4)}` : 'Not sent'}
          </span>
        </Fact>
      </dl>

      <Section title="What was found">
        {found.length > 0 ? (
          <ul className="m-0 flex list-none flex-wrap gap-2 p-0">
            {found.map((item) => (
              <li key={`${'output' in item}${item.type}`} className="rounded-full bg-segment px-2.5 py-1 text-xs">
                {detectionName(item.type, 'long')} ×{item.count}
                {'output' in item && ' in the answer'}
              </li>
            ))}
          </ul>
        ) : (
          <p className="m-0 text-[13px]">{event.data_class ? 'Nothing sensitive' : 'Not checked'}</p>
        )}
        <p className="m-0 text-xs text-muted">Only the type and count are recorded. The values and the prompt are never stored.</p>
      </Section>

      <Section title="Why this decision">
        <ol className="m-0 flex list-decimal flex-col gap-2 pl-[18px] text-[13px] leading-normal text-secondary">
          {reasons(event).map((reason, index) => (
            <li key={index}>
              {reason.text}
              {reason.code && <code className="break-words font-mono text-ink">{reason.code}</code>}
              {reason.after}
            </li>
          ))}
        </ol>
      </Section>

      <Section title="Request">
        <dl className="m-0 grid grid-cols-3 gap-2.5">
          {[
            ['Weir checks', duration(event.latency_weir_ms)],
            ['Model time', duration(event.latency_model_ms)],
            ['Tokens', tokens],
          ].map(([label, value]) => (
            <div key={label} className="flex flex-col gap-1 rounded-[10px] bg-page p-3">
              <dt className="text-xs text-muted">{label}</dt>
              <dd className="m-0 font-mono text-[15px] font-medium">{value}</dd>
            </div>
          ))}
        </dl>
      </Section>
    </>
  )
}

function AdminDetails({ event }: { event: EventDetail }) {
  return (
    <dl className="m-0 grid grid-cols-2 gap-x-5 gap-y-3.5 text-[13px]">
      <Fact label="Action">{actionText(event)}</Fact>
      <Fact label="Changed by">{event.admin ?? 'Weir'}</Fact>
      <Fact label="Changed item">{event.target_type ? words(event.target_type) : 'None'}</Fact>
      <Fact label="Item ID">
        <span className="font-mono">{event.target_id ?? 'None'}</span>
      </Fact>
    </dl>
  )
}

function integrityState(event: EventDetail, verify: ReturnType<typeof useVerify>) {
  const result = verify.data
  if (!result) return verify.isError ? { text: 'Could not check', tone: 'text-muted' } : { text: 'Checking', tone: 'text-muted' }
  if (result.ok) return { text: 'Verified', tone: 'text-primary' }
  if (result.first_bad_seq !== null && event.seq >= result.first_bad_seq) {
    return { text: 'Chain broken here or before', tone: 'text-danger' }
  }
  return { text: 'Verified', tone: 'text-primary' }
}

function Integrity({ event }: { event: EventDetail }) {
  const state = integrityState(event, useVerify())
  const broken = state.tone === 'text-danger'
  return (
    <section
      aria-labelledby="integrity"
      className={`flex flex-col gap-2.5 rounded-xl border p-3.5 ${
        broken ? 'border-danger bg-danger-soft' : state.tone === 'text-primary' ? 'border-primary-line bg-primary-tint' : 'border-line'
      }`}
    >
      <div className="flex items-center justify-between gap-2">
        <h3 id="integrity" className="m-0 text-sm font-semibold">
          Integrity
        </h3>
        <span role="status" className={`text-xs font-medium ${state.tone}`}>
          {state.text}
        </span>
      </div>
      <dl className="m-0 flex flex-col gap-1.5 text-xs">
        {[
          ['Event ID', event.id],
          ['Hash', shortHash(event.hash)],
          ['Previous hash', shortHash(event.prev_hash)],
        ].map(([label, value]) => (
          <div key={label} className="flex justify-between gap-2">
            <dt className="text-muted">{label}</dt>
            <dd className="m-0 break-all font-mono">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

function Details({ event }: { event: EventDetail }) {
  const [copied, setCopied] = useState<'yes' | 'no' | null>(null)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(event, null, 2))
      setCopied('yes')
    } catch {
      setCopied('no')
    }
  }
  return (
    <>
      {event.kind === 'admin' ? <AdminDetails event={event} /> : <RequestDetails event={event} />}
      <Integrity event={event} />
      <div className="flex flex-wrap items-center gap-2.5">
        <Button onClick={() => void copy()}>Copy as JSON</Button>
        {event.matched_rules.length > 0 && (
          <Link to={paths.policies} className={buttonClass('secondary', 'md')}>
            Open rule
          </Link>
        )}
        <span role="status" className="text-xs text-muted">
          {copied === 'yes' && 'Copied'}
          {copied === 'no' && 'Could not copy'}
        </span>
      </div>
    </>
  )
}
