import { useId, type ReactNode } from 'react'
import { useApplicationOptions, type Filters } from '../api'
import { Input, SelectControl } from '../../../shared/components'
import { dataClassNames, decisionNames } from '../format'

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
          <SelectControl
            placeholder="All applications"
            id={id}
            className="w-auto min-w-[170px]"
            value={filters.applicationId}
            onValueChange={(value) => onChange({ ...filters, applicationId: value })}
            options={[
              { value: '', label: 'All applications' },
              ...(applications.data ?? []).map((application) => ({ value: application.id, label: application.name })),
            ]}
          />
        )}
      </Labelled>
      <Labelled label="Data class">
        {(id) => (
          <SelectControl
            placeholder="Any data class"
            id={id}
            className="w-auto min-w-[140px]"
            value={filters.dataClass}
            onValueChange={(value) => onChange({ ...filters, dataClass: value as Filters['dataClass'] })}
            options={[{ value: '', label: 'Any' }, ...Object.entries(dataClassNames).map(([value, label]) => ({ value, label }))]}
          />
        )}
      </Labelled>
      <Labelled label="Decision">
        {(id) => (
          <SelectControl placeholder="Any decision"
            id={id}
            className="w-auto min-w-[140px]"
            value={filters.decision}
            onValueChange={(value) => onChange({ ...filters, decision: value as Filters['decision'] })}
            options={[{ value: '', label: 'Any' }, ...Object.entries(decisionNames).map(([value, label]) => ({ value, label }))]}
          />
        )}
      </Labelled>
      <Labelled label="Search" className="flex-[1_1_200px]">
        {(id) => (
          <Input
            id={id}
            type="search"
            maxLength={200}
            placeholder="Event ID or rule name"
            value={filters.search}
            onChange={(event) => onChange({ ...filters, search: event.target.value })}
          />
        )}
      </Labelled>
    </div>
  )
}
