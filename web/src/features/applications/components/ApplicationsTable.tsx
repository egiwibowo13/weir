import { Link } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { cn } from '../../../shared/cn'
import { ModeChip, Table } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import type { Application } from '../api'
import { count, rateLimit, usageOfApp } from '../format'

interface ApplicationsTableProps {
  applications: Application[]
  selectedId: string | undefined
  /** Missing while usage loads or cannot be loaded. */
  usage: Schemas['Usage'] | undefined
  usagePending: boolean
}

function protectedText(share: number | null, mode: Application['mode']) {
  if (share === null) return 'No data'
  return `${share}%${mode === 'monitor' ? ' (logging only)' : ''}`
}

export function ApplicationsTable({ applications, selectedId, usage, usagePending }: ApplicationsTableProps) {
  const unknown = usagePending ? '…' : 'Not available'
  return (
    <section aria-label="All applications" className="rounded-xl border border-line bg-surface">
      <Table label="Applications list" minWidth={760}>
        <thead>
          <tr>
            <th scope="col" className="w-[24%]">Name</th>
            <th scope="col" className="w-[14%]">Privacy mode</th>
            <th scope="col" className="w-[10%]">Keys</th>
            <th scope="col" className="w-[16%]">Requests (24h)</th>
            <th scope="col" className="w-[14%]">Protected</th>
            <th scope="col" className="w-[22%]">Rate limit</th>
          </tr>
        </thead>
        <tbody>
          {applications.map((application) => {
            const selected = application.id === selectedId
            const row = usage && usageOfApp(usage, application.id)
            return (
              <tr key={application.id} className={cn(selected && '[&>*]:bg-primary-tint')}>
                <th scope="row">
                  <Link
                    to={`${paths.applications}/${application.id}`}
                    aria-current={selected ? 'true' : undefined}
                    className="text-ink no-underline hover:underline"
                  >
                    {application.name}
                  </Link>
                </th>
                <td>
                  <ModeChip value={application.mode} />
                </td>
                <td>{count(application.key_count)}</td>
                <td className="font-mono">{row ? count(row.requests) : unknown}</td>
                <td>{row ? protectedText(row.protected, application.mode) : unknown}</td>
                <td>{rateLimit(application.rpm_limit)}</td>
              </tr>
            )
          })}
        </tbody>
      </Table>
    </section>
  )
}
