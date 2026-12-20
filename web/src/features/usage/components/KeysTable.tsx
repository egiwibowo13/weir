import { cn } from '../../../shared/cn'
import { Card, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import type { KeyUsage } from '../api'
import { budgetShare, compact, costText, count, lastUsed, maskedKey, money } from '../format'

interface KeysTableProps {
  keys: KeyUsage[]
  selectedId?: string
  onSelect: (id: string) => void
}

export function KeysTable({ keys, selectedId, onSelect }: KeysTableProps) {
  return (
    <Card title="By API key" actions={<span className="text-xs text-muted">Select a key to see its details</span>}>
      <Table label="Usage by API key" minWidth={980} bordered>
        <TableHeader>
          <TableRow>
            <TableHead className="w-[26%]">Key</TableHead>
            <TableHead className="w-[20%]">Application</TableHead>
            <TableHead>Requests</TableHead>
            <TableHead>Tokens in</TableHead>
            <TableHead>Tokens out</TableHead>
            <TableHead className="w-[16%]">Cost and budget</TableHead>
            <TableHead>Last used</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {keys.map((key) => {
            const selected = key.api_key_id === selectedId
            return (
              <TableRow key={key.api_key_id} selected={selected} onActivate={() => onSelect(key.api_key_id)}>
                <TableHead scope="row">
                  <button
                    type="button"
                    aria-pressed={selected}
                    aria-label={`Show details of ${key.name}`}
                    onClick={() => onSelect(key.api_key_id)}
                    className="flex cursor-pointer flex-col gap-0.5 border-0 bg-transparent p-0 text-left font-[inherit] text-ink"
                  >
                    <span className="font-semibold">{key.name}</span>
                    <span className="font-mono text-xs font-normal text-muted">{maskedKey(key)}</span>
                  </button>
                </TableHead>
                <TableCell>{key.application}</TableCell>
                <TableCell className="font-mono">{count(key.requests)}</TableCell>
                <TableCell className="font-mono">{compact(key.tokens_in)}</TableCell>
                <TableCell className="font-mono">{compact(key.tokens_out)}</TableCell>
                <TableCell>
                  <CostAndBudget keyUsage={key} />
                </TableCell>
                <TableCell>{lastUsed(key.last_used_at)}</TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </Card>
  )
}

/** What a key cost, and how much of its budget that is. */
function CostAndBudget({ keyUsage }: { keyUsage: KeyUsage }) {
  const budget = keyUsage.budget
  if (!budget) {
    return (
      <span className={cn('font-mono', keyUsage.cost_usd === null && 'text-muted')}>
        {keyUsage.cost_usd === null ? costText(null) : `${money(keyUsage.cost_usd)}, no budget`}
      </span>
    )
  }
  const share = budgetShare(budget.spent_usd, budget.monthly_limit_usd)
  return (
    <div className="flex flex-col gap-1.5">
      <span className="font-mono">
        {money(budget.spent_usd)} of {money(budget.monthly_limit_usd)}
      </span>
      <div
        role="progressbar"
        aria-label="Budget spent"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={share}
        className="h-1.5 rounded-[3px] bg-line"
      >
        <div
          className={cn('h-1.5 rounded-[3px]', share >= budget.alert_pct ? 'bg-danger' : 'bg-primary')}
          style={{ width: `${share}%` }}
        />
      </div>
    </div>
  )
}
