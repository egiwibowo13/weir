import { Link } from 'react-router'
import { DataClassChip, DecisionChip, Table } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { ActivityEvent } from '../api'
import { actionText, detectedText, tableTime } from '../format'

const columns = [
  ['Time', '10%'],
  ['Application', '15%'],
  ['Data class', '11%'],
  ['Detected', '20%'],
  ['Decision', '11%'],
  ['Rule', '17%'],
  ['Model', '16%'],
] as const

const none = <span className="text-muted">None</span>

function Time({ event }: { event: ActivityEvent }) {
  return (
    <td className="align-top font-mono">
      <Link to={`${paths.activity}/${event.id}`}>{tableTime(event.ts)}</Link>
    </td>
  )
}

function Row({ event }: { event: ActivityEvent }) {
  if (event.kind === 'admin') {
    return (
      <tr>
        <Time event={event} />
        <td colSpan={columns.length - 1} className="align-top">
          <span className="text-muted">Admin change:</span> {actionText(event)}
          {event.admin && <span className="text-muted"> by {event.admin}</span>}
        </td>
      </tr>
    )
  }
  return (
    <tr>
      <Time event={event} />
      <td className="align-top">{event.application ?? none}</td>
      <td className="align-top">{event.data_class ? <DataClassChip value={event.data_class} /> : none}</td>
      <td className="align-top">
        {event.detections.length > 0 ? (
          detectedText(event.detections)
        ) : // A request refused before the privacy check has no class.
        event.data_class ? (
          <span className="text-muted">Nothing sensitive</span>
        ) : (
          <span className="text-muted">Not checked</span>
        )}
      </td>
      <td className="align-top">{event.decision ? <DecisionChip value={event.decision} /> : none}</td>
      <td className="align-top font-mono text-xs">{event.matched_rules.join(', ') || <span className="font-sans text-[13px] text-muted">None</span>}</td>
      <td className="align-top">{event.model ?? none}</td>
    </tr>
  )
}

export function EventsTable({ events }: { events: ActivityEvent[] }) {
  return (
    <section className="overflow-hidden rounded-xl border border-line bg-surface">
      <Table label="Events" minWidth={980}>
        <thead>
          <tr>
            {columns.map(([name, width]) => (
              <th key={name} scope="col" style={{ width }}>
                {name}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {events.map((event) => (
            <Row key={event.id} event={event} />
          ))}
        </tbody>
      </Table>
    </section>
  )
}
