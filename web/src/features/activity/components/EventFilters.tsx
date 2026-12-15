import { useId, type ReactNode } from 'react'
import { useApplicationOptions, type Filters } from '../api'
import { dataClassNames, decisionNames } from '../format'

const control = 'h-[38px] rounded-lg border border-input bg-surface px-2.5 text-[13px] text-ink'

function Labelled({ label, className, children }: { label: string; className?: string; children: (id: string) => ReactNode }) {
  const id = useId()
  return (
    <div className={`flex flex-col gap-1.5 ${className ?? ''}`}>
      <label htmlFor={id} className="text-xs text-muted">
        {label}
      </label>
      {children(id)}
    </div>
  )
}

export function EventFilters({ filters, onChange }: { filters: Filters; onChange: (filters: Filters) => void }) {
  // The filter works without names, with All applications only.
  const applications = useApplicationOptions()
  return (
    <div role="group" aria-label="Filters" className="flex flex-wrap items-end gap-2.5">
      <Labelled label="Application">
        {(id) => (
          <select
            id={id}
            className={`${control} min-w-[170px]`}
            value={filters.applicationId}
            onChange={(event) => onChange({ ...filters, applicationId: event.target.value })}
          >
            <option value="">All applications</option>
            {applications.data?.map((application) => (
              <option key={application.id} value={application.id}>
                {application.name}
              </option>
            ))}
          </select>
        )}
      </Labelled>
      <Labelled label="Data class">
        {(id) => (
          <select
            id={id}
            className={`${control} min-w-[140px]`}
            value={filters.dataClass}
            onChange={(event) => onChange({ ...filters, dataClass: event.target.value as Filters['dataClass'] })}
          >
            <option value="">Any</option>
            {Object.entries(dataClassNames).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        )}
      </Labelled>
      <Labelled label="Decision">
        {(id) => (
          <select
            id={id}
            className={`${control} min-w-[140px]`}
            value={filters.decision}
            onChange={(event) => onChange({ ...filters, decision: event.target.value as Filters['decision'] })}
          >
            <option value="">Any</option>
            {Object.entries(decisionNames).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        )}
      </Labelled>
      <Labelled label="Search" className="flex-[1_1_200px]">
        {(id) => (
          <input
            id={id}
            type="search"
            maxLength={200}
            placeholder="Event ID or rule name"
            className={control}
            value={filters.search}
            onChange={(event) => onChange({ ...filters, search: event.target.value })}
          />
        )}
      </Labelled>
    </div>
  )
}
