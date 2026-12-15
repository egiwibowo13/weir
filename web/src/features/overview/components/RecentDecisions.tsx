import { Link } from 'react-router'
import { Card, DataClassChip, DecisionChip, Table } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { Overview } from '../api'
import { eventTime } from '../format'

export function RecentDecisions({ recent }: { recent: Overview['recent'] }) {
  return (
    <Card
      title="Recent decisions"
      className="flex-[2_1_520px]"
      actions={
        <Link to={paths.activity} className="text-[13px] font-medium">
          View all activity
        </Link>
      }
    >
      {recent.length === 0 ? (
        <p className="m-0 text-sm text-muted">No decisions yet</p>
      ) : (
        <Table label="Latest decisions" minWidth={640} bordered>
          <thead>
            <tr>
              <th scope="col" className="w-[14%]">Time</th>
              <th scope="col" className="w-[22%]">Application</th>
              <th scope="col" className="w-[16%]">Data class</th>
              <th scope="col" className="w-[16%]">Decision</th>
              <th scope="col" className="w-[32%]">Model</th>
            </tr>
          </thead>
          <tbody>
            {recent.map((event) => (
              <tr key={event.event_id}>
                <td className="font-mono whitespace-nowrap">{eventTime(event.ts)}</td>
                <td>{event.application}</td>
                <td>
                  <DataClassChip value={event.data_class} />
                </td>
                <td>
                  <DecisionChip value={event.decision} />
                </td>
                <td>{event.model ?? 'No model'}</td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
    </Card>
  )
}
