import { Link, useNavigate } from 'react-router'
import type { Schemas } from '../../../shared/api'
import { ModeChip, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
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
  const navigate = useNavigate()
  const unknown = usagePending ? '…' : 'Not available'
  return (
    <section aria-label="All applications" className="rounded-xl border border-line bg-surface">
      <Table label="Applications list" minWidth={760}>
        <TableHeader>
          <TableRow>
            <TableHead className="w-[24%]">Name</TableHead>
            <TableHead className="w-[14%]">Privacy mode</TableHead>
            <TableHead className="w-[10%]">Keys</TableHead>
            <TableHead className="w-[16%]">Requests (24h)</TableHead>
            <TableHead className="w-[14%]">Protected</TableHead>
            <TableHead className="w-[22%]">Rate limit</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {applications.map((application) => {
            const selected = application.id === selectedId
            const row = usage && usageOfApp(usage, application.id)
            return (
              <TableRow key={application.id} selected={selected} onActivate={() => void navigate(`${paths.applications}/${application.id}`)}>
                <TableHead scope="row">
                  <Link
                    to={`${paths.applications}/${application.id}`}
                    aria-current={selected ? 'true' : undefined}
                    className="text-ink no-underline hover:underline"
                  >
                    {application.name}
                  </Link>
                </TableHead>
                <TableCell>
                  <ModeChip value={application.mode} />
                </TableCell>
                <TableCell>{count(application.key_count)}</TableCell>
                <TableCell className="font-mono">{row ? count(row.requests) : unknown}</TableCell>
                <TableCell>{row ? protectedText(row.protected, application.mode) : unknown}</TableCell>
                <TableCell>{rateLimit(application.rpm_limit)}</TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </section>
  )
}
