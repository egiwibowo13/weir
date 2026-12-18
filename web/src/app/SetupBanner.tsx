import { Link } from 'react-router'
import { useSetupProgress } from '../shared/api'
import { buttonClass } from '../shared/components'
import { paths } from '../shared/paths'

/** Asks an admin to finish the first run steps. Shows nothing once setup is complete. */
export function SetupBanner() {
  const progress = useSetupProgress()
  if (!progress.data || progress.data.complete) return null
  return (
    <section
      aria-label="Setup"
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-primary bg-primary-tint px-4 py-3"
    >
      <p className="m-0 text-sm text-secondary">
        <strong className="font-semibold text-ink">Setup is not finished.</strong> Connect a provider and create an
        application to start using Weir.
      </p>
      <Link to={paths.setup} className={buttonClass('primary', 'sm')}>
        Finish setup
      </Link>
    </section>
  )
}
