import { Chip } from '../../../shared/components'
import { cn } from '../../../shared/cn'
import type { Detector } from '../api'

type Pack = Detector['pack']

const packs: { id: Pack; name: string; description: string }[] = [
  { id: 'global', name: 'Global', description: 'Email, phone, card numbers, IBAN, IP address, URLs with tokens' },
  { id: 'indonesia', name: 'Indonesia', description: 'NIK, NPWP, KK number, BPJS, local bank accounts, plate numbers' },
  { id: 'secrets', name: 'Secrets', description: 'API keys, private keys, access tokens, connection strings' },
  { id: 'ner', name: 'Names and addresses', description: 'Person names, organizations, free text addresses' },
]

export function PackCards({ detectors }: { detectors: Detector[] }) {
  return (
    <section aria-labelledby="packs" className="flex flex-col gap-3">
      <h2 id="packs" className="m-0 text-base font-semibold">
        Detector packs
      </h2>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(240px,1fr))] gap-4">
        {packs.map((pack) => {
          const own = detectors.filter((item) => item.pack === pack.id)
          const active = own.some((item) => item.enabled)
          return (
            <div
              key={pack.id}
              className={cn(
                'flex flex-col gap-2 rounded-xl border bg-surface p-[18px]',
                active ? 'border-[#B9DCD9]' : 'border-line',
              )}
            >
              <div className="flex items-center justify-between">
                <span className="text-[15px] font-semibold">{pack.name}</span>
                <Chip tone={active ? 'teal' : 'gray'}>{active ? 'Active' : 'Off'}</Chip>
              </div>
              <span className="text-[13px] leading-normal text-muted">{pack.description}</span>
              <span className="text-xs text-muted">
                {own.length} {own.length === 1 ? 'detector' : 'detectors'}
              </span>
            </div>
          )
        })}
      </div>
    </section>
  )
}
