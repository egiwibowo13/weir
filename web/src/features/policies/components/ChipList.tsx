import { SelectControl, type SelectOption } from '../../../shared/components'

interface ChipListProps {
  items: { id: string; label: string }[]
  /** Shown when there are no items. */
  empty: string
  addLabel: string
  addOptions: SelectOption[]
  onAdd: (id: string) => void
  onRemove: (id: string) => void
  readOnly?: boolean
}

/** Chosen values as chips, with a menu to add more. */
export function ChipList({ items, empty, addLabel, addOptions, onAdd, onRemove, readOnly }: ChipListProps) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      {items.length === 0 && <span className="text-[13px] text-muted">{empty}</span>}
      {items.map((item) => (
        <span key={item.id} className="inline-flex items-center gap-1.5 rounded-lg bg-segment py-1 pr-1 pl-2.5 text-[13px]">
          {item.label}
          {!readOnly && (
            <button
              type="button"
              aria-label={`Remove ${item.label}`}
              onClick={() => onRemove(item.id)}
              className="inline-flex h-6 w-6 items-center justify-center rounded-md border-0 bg-transparent p-0 text-secondary hover:bg-line"
            >
              <svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M3 3l10 10M13 3L3 13" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
              </svg>
            </button>
          )}
        </span>
      ))}
      {!readOnly && addOptions.length > 0 && (
        <SelectControl
          placeholder={addLabel}
          aria-label={addLabel}
          value=""
          onValueChange={(value) => value && onAdd(value)}
          options={addOptions}
          className="h-8 w-auto border-dashed text-[13px] text-primary"
        />
      )}
    </div>
  )
}
