import { Link } from 'react-router'
import { DataClassChip, DecisionChip, EmptyState, ErrorState, Loading, Panel, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useApplicationEvents } from '../api'

const clock = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })

const words = (type: string) => {
  const text = type.replace(/_/g, ' ').toLowerCase()
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function when(ts: string) {
  const at = new Date(ts)
  return at.toDateString() === new Date().toDateString() ? clock.format(at) : `${day.format(at)}, ${clock.format(at)}`
}

export function ActivityTab({ applicationId }: { applicationId: string }) {
  const events = useApplicationEvents(applicationId, 10)
  const rows = events.data?.data.filter((event) => event.kind === 'request')

  return (
    <Panel
      title="Recent decisions"
      flush
      action={<Link to={paths.activity} className="text-[13px] font-medium">Open in Activity</Link>}
    >
      {events.isPending ? (
        <div className="p-5">
          <Loading />
        </div>
      ) : !rows ? (
        <div className="p-5">
          <ErrorState error={events.error} onRetry={() => void events.refetch()} />
        </div>
      ) : rows.length === 0 ? (
        <EmptyState title="No requests yet" description="Decisions appear here after this application sends a request." />
      ) : (
        <Table label="Recent decisions" minWidth={620}>
          <TableHeader>
            <TableRow>
              <TableHead>Time</TableHead>
              <TableHead>Data class</TableHead>
              <TableHead>Detected</TableHead>
              <TableHead>Decision</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((event) => (
              <TableRow key={event.id}>
                <TableCell className="font-mono">
                  <Link to={`${paths.activity}/${event.id}`}>{when(event.ts)}</Link>
                </TableCell>
                <TableCell>{event.data_class ? <DataClassChip value={event.data_class} /> : <span className="text-muted">Not checked</span>}</TableCell>
                <TableCell>
                  {event.detections.length > 0 ? (
                    event.detections.map((d) => `${words(d.type)} ×${d.count}`).join(', ')
                  ) : (
                    <span className="text-muted">Nothing sensitive</span>
                  )}
                </TableCell>
                <TableCell>{event.decision ? <DecisionChip value={event.decision} /> : <span className="text-muted">None</span>}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Panel>
  )
}
