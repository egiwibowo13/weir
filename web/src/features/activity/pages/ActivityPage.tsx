import { useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { Button, EmptyState, ErrorState, Loading, PageHeader, buttonClass } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { exportUrl, noFilters, useEvents, type Filters } from '../api'
import { EventDrawer } from '../components/EventDrawer'
import { EventFilters } from '../components/EventFilters'
import { EventsTable } from '../components/EventsTable'
import { IntegrityBanner } from '../components/IntegrityBanner'
import { useDebounced } from '../useDebounced'

export function ActivityPage() {
  const { eventId } = useParams()
  const navigate = useNavigate()
  const [filters, setFilters] = useState<Filters>(noFilters)
  // The cursors of the pages passed, so that Previous can go back.
  const [cursors, setCursors] = useState<string[]>([])
  const search = useDebounced(filters.search, 300)
  const applied = { ...filters, search }
  const events = useEvents(applied, cursors.at(-1))

  const change = (next: Filters) => {
    setFilters(next)
    setCursors([])
  }

  const page = events.data
  const filtered = Object.values(applied).some((value) => value.trim() !== '')
  const next = page?.next_cursor
  // The page shown is not the one of the search typed, so its cursors are not either.
  const stale = events.isPlaceholderData || search !== filters.search

  return (
    <>
      <PageHeader
        title="Activity"
        subtitle="Every decision Weir made. Prompt content is never stored."
        actions={
          <a className={buttonClass('secondary', 'md')} href={exportUrl(applied)} download>
            Export CSV
          </a>
        }
      />
      <IntegrityBanner />
      <EventFilters filters={filters} onChange={change} />

      {events.isPending ? (
        <Loading />
      ) : events.isError ? (
        <ErrorState error={events.error} onRetry={() => void events.refetch()} />
      ) : !page || page.data.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          {filtered ? (
            <EmptyState
              title="No events match these filters"
              action={<Button onClick={() => change(noFilters)}>Clear filters</Button>}
            />
          ) : (
            <EmptyState title="No events yet" description="Events show up here once your applications send requests." />
          )}
        </div>
      ) : (
        <EventsTable events={page.data} />
      )}

      {page && !events.isError && (page.data.length > 0 || cursors.length > 0) && (
        <div className="flex flex-wrap items-center justify-between gap-3 text-[13px] text-muted">
          <span role="status">
            Showing {page.data.length} {page.data.length === 1 ? 'event' : 'events'}. Select a time to see the event.
          </span>
          <div className="flex gap-2">
            <Button
              size="sm"
              disabled={cursors.length === 0 || stale}
              onClick={() => setCursors(cursors.slice(0, -1))}
            >
              Previous
            </Button>
            <Button size="sm" disabled={!next || stale} onClick={() => next && setCursors([...cursors, next])}>
              Next
            </Button>
          </div>
        </div>
      )}

      {eventId && <EventDrawer key={eventId} id={eventId} onClose={() => void navigate(paths.activity)} />}
    </>
  )
}
