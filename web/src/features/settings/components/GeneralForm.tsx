import { useState } from 'react'
import { errorMessage } from '../../../shared/api'
import { Button, Card, Checkbox, Field, ModeCards, Select, Toggle } from '../../../shared/components'
import type { Settings, SettingsPatch } from '../api'
import { useUpdateSettings } from '../api'

type Pack = Settings['detector_packs'][number]

const retention = [
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
  { value: '1095', label: '3 years' },
]

const optionalPacks: { value: Pack; label: string }[] = [
  { value: 'global', label: 'Global' },
  { value: 'indonesia', label: 'Indonesia' },
]

function timezones(current: string) {
  const all = typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : []
  const zones = all.includes(current) ? all : [current, ...all]
  return zones.map((zone) => ({ value: zone, label: zone }))
}

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every((item) => b.includes(item))

export function GeneralForm({ settings }: { settings: Settings }) {
  const update = useUpdateSettings()
  const [name, setName] = useState(settings.name)
  const [timezone, setTimezone] = useState(settings.timezone)
  const [mode, setMode] = useState(settings.default_mode)
  const [packs, setPacks] = useState<Pack[]>(settings.detector_packs)
  const [ner, setNer] = useState(settings.ner_enabled)
  const [days, setDays] = useState(String(settings.retention_days))
  const [saved, setSaved] = useState(false)

  const locked = (field: string) => settings.managed_by_file.includes(field)
  const lockHint = (field: string) => (locked(field) ? 'Set in weir.yaml' : undefined)

  const patch: SettingsPatch = {}
  if (!locked('name') && name.trim() !== settings.name) patch.name = name.trim()
  if (!locked('timezone') && timezone !== settings.timezone) patch.timezone = timezone
  if (!locked('default_mode') && mode !== settings.default_mode) patch.default_mode = mode
  if (!locked('detector_packs') && !sameSet(packs, settings.detector_packs)) patch.detector_packs = packs
  if (!locked('ner_enabled') && ner !== settings.ner_enabled) patch.ner_enabled = ner
  if (!locked('retention_days') && Number(days) !== settings.retention_days) patch.retention_days = Number(days)
  const dirty = Object.keys(patch).length > 0

  function discard() {
    setName(settings.name)
    setTimezone(settings.timezone)
    setMode(settings.default_mode)
    setPacks(settings.detector_packs)
    setNer(settings.ner_enabled)
    setDays(String(settings.retention_days))
    setSaved(false)
    update.reset()
  }

  function togglePack(pack: Pack, on: boolean) {
    setPacks((current) => (on ? [...current, pack] : current.filter((item) => item !== pack)))
  }

  const retentionOptions = retention.some((o) => o.value === days)
    ? retention
    : [...retention, { value: days, label: `${days} days` }]

  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        setSaved(false)
        update.mutate(patch, { onSuccess: () => setSaved(true) })
      }}
      className="flex flex-col gap-6"
    >
      <Card title="General" padding="lg" className="gap-[18px]">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(260px,1fr))] gap-[18px]">
          <Field
            placeholder="Your company"
            label="Organization name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            disabled={locked('name')}
            hint={lockHint('name')}
          />
          <Select
            placeholder="Select a time zone"
            label="Time zone"
            value={timezone}
            onValueChange={(value) => setTimezone(value)}
            options={timezones(settings.timezone)}
            disabled={locked('timezone')}
            hint={lockHint('timezone')}
          />
        </div>
      </Card>

      <Card title="Privacy defaults" padding="lg" className="gap-[18px]">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(260px,1fr))] gap-[18px]">
          <div className="col-span-full flex flex-col gap-1.5">
            <ModeCards
              label="Default mode for new apps"
              value={mode}
              onChange={(value) => setMode(value)}
              disabled={locked('default_mode')}
            />
            {lockHint('default_mode') && <span className="text-xs text-muted">{lockHint('default_mode')}</span>}
          </div>
          <fieldset className="m-0 flex min-w-0 flex-col gap-2 border-0 p-0">
            <legend className="p-0 pb-1.5 text-[13px] font-medium">Detector packs</legend>
            {optionalPacks.map((pack) => (
              <label key={pack.value} className="flex items-center gap-2 text-sm">
                <Checkbox
                  checked={packs.includes(pack.value)}
                  disabled={locked('detector_packs')}
                  onCheckedChange={(checked) => togglePack(pack.value, checked === true)}
                />
                {pack.label}
              </label>
            ))}
            <label className="flex items-center gap-2 text-sm">
              <Checkbox checked disabled aria-describedby="secrets-note" />
              Secrets
            </label>
            <span id="secrets-note" className="text-xs text-muted">
              Secret detection is always on.
            </span>
            {locked('detector_packs') && <span className="text-xs text-muted">Set in weir.yaml</span>}
          </fieldset>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-4 border-t border-line-soft pt-3.5">
          <div className="flex max-w-[560px] flex-col gap-1">
            <span className="text-sm font-medium">Name detection</span>
            <span className="text-[13px] leading-normal text-muted">
              Uses the NER service to find names and free text addresses. Accuracy for Indonesian text is still being
              measured.
            </span>
            {locked('ner_enabled') && <span className="text-xs text-muted">Set in weir.yaml</span>}
          </div>
          <Toggle label="Name detection" checked={ner} onChange={setNer} disabled={locked('ner_enabled')} />
        </div>
      </Card>

      <Card title="Audit log" padding="lg" className="gap-[18px]">
        <div className="grid grid-cols-[repeat(auto-fit,minmax(260px,1fr))] gap-[18px]">
          <Select
            placeholder="Select a period"
            label="Keep events for"
            value={days}
            onValueChange={(value) => setDays(value)}
            options={retentionOptions}
            disabled={locked('retention_days')}
            hint={lockHint('retention_days')}
          />
          <div className="flex flex-col gap-1.5">
            <span className="text-[13px] font-medium">Prompt content</span>
            <span className="pt-2.5 text-sm font-medium text-primary">Never stored</span>
          </div>
        </div>
      </Card>

      {update.isError && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {errorMessage(update.error)}
        </p>
      )}
      {saved && !dirty && (
        <p role="status" className="m-0 text-[13px] text-primary">
          Settings saved
        </p>
      )}
      <div className="flex justify-end gap-2.5">
        <Button onClick={discard} disabled={!dirty || update.isPending}>
          Discard
        </Button>
        <Button type="submit" variant="primary" disabled={!dirty || update.isPending}>
          {update.isPending ? 'Saving…' : 'Save changes'}
        </Button>
      </div>
    </form>
  )
}
