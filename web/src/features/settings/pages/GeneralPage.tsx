import { ErrorState, Loading } from '../../../shared/components'
import { useSettings } from '../api'
import { GeneralForm } from '../components/GeneralForm'
import { SettingsHeader } from '../components/SettingsHeader'

export function GeneralPage() {
  const settings = useSettings()
  return (
    <div className="flex max-w-[980px] flex-col gap-6">
      <SettingsHeader subtitle="Defaults for every project in this workspace" />
      {settings.isPending ? (
        <Loading />
      ) : !settings.data ? (
        <ErrorState error={settings.error} onRetry={() => void settings.refetch()} />
      ) : (
        <>
          {settings.data.managed_by_file.length > 0 && (
            <div
              role="note"
              className="flex flex-wrap items-center gap-2.5 rounded-xl border border-[#C7D5F7] bg-[#F3F6FE] px-4 py-3.5 text-[13px] text-[#1A3A9C]"
            >
              <span>
                Some values come from <code className="font-mono">weir.yaml</code>. The file always wins, so those
                fields are locked here.
              </span>
            </div>
          )}
          <GeneralForm settings={settings.data} />
        </>
      )}
    </div>
  )
}
