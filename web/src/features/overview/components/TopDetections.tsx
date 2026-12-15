import { cn } from '../../../shared/cn'
import { Card } from '../../../shared/components'
import type { Overview } from '../api'
import { count, detectionName } from '../format'

type Detection = Overview['top_detections'][number]

const secrets = new Set(['SECRET_API_KEY', 'PRIVATE_KEY', 'JWT', 'DB_CONNECTION'])

/** Red for secrets, blue for restricted data, teal for the rest. */
function color({ type, data_class }: Detection) {
  if (secrets.has(type)) return 'bg-danger'
  return data_class === 'restricted' ? 'bg-local' : 'bg-primary'
}

export function TopDetections({ detections }: { detections: Detection[] }) {
  const highest = Math.max(1, ...detections.map((d) => d.count))
  return (
    <Card title="Top detections" className="flex-[1_1_280px]">
      {detections.length === 0 ? (
        <p className="m-0 text-sm text-muted">Nothing detected in this range</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-3.5 p-0">
          {detections.map((d) => (
            <li key={d.type} className="flex flex-col gap-1.5">
              <div className="flex justify-between gap-3 text-[13px]">
                <span>{detectionName(d.type)}</span>
                <span className="font-mono text-muted">{count(d.count)}</span>
              </div>
              <div aria-hidden="true" className="h-1.5 rounded-[3px] bg-line-soft">
                <div
                  className={cn('h-1.5 rounded-[3px]', color(d))}
                  style={{ width: `${Math.max(2, Math.round((d.count / highest) * 100))}%` }}
                />
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  )
}
