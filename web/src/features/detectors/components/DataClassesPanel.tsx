import { Card } from '../../../shared/components'

const classes = [
  {
    name: 'Restricted',
    text: 'Health, biometrics, children, finances, card numbers. Also name with NIK and address together.',
    box: 'bg-danger-soft',
    head: 'text-danger',
    body: 'text-[#5B3A36]',
  },
  {
    name: 'Confidential',
    text: 'Personal identifiers, contact details, secrets',
    box: 'bg-warning-soft',
    head: 'text-warning',
    body: 'text-[#5C4320]',
  },
  {
    name: 'Internal',
    text: 'Your custom word lists and company terms',
    box: 'bg-[#F1F3F6]',
    head: 'text-secondary',
    body: 'text-secondary',
  },
  {
    name: 'Public',
    text: 'Nothing sensitive found',
    box: 'bg-primary-soft',
    head: 'text-primary',
    body: 'text-[#2E4F4D]',
  },
]

export function DataClassesPanel() {
  return (
    <Card title="Data classes" className="flex-[2_1_320px]" padding="md">
      <p className="m-0 text-[13px] leading-normal text-muted">A request takes the highest class found in it.</p>
      <div className="flex flex-col gap-2.5">
        {classes.map((item) => (
          <div key={item.name} className={`flex flex-col gap-1 rounded-[10px] p-3 ${item.box}`}>
            <span className={`text-sm font-semibold ${item.head}`}>{item.name}</span>
            <span className={`text-xs leading-normal ${item.body}`}>{item.text}</span>
          </div>
        ))}
      </div>
    </Card>
  )
}
