import { NavLink } from 'react-router'
import type { GatewayHealth } from '../api'
import { cn } from '../cn'
import { paths } from '../paths'
import { Logo } from './Logo'

const items = [
  { label: 'Overview', to: paths.overview },
  { label: 'Applications', to: paths.applications },
  { label: 'Providers and Models', to: paths.providers },
  { label: 'Policies', to: paths.policies },
  { label: 'Detectors', to: paths.detectors },
  { label: 'Activity', to: paths.activity },
  { label: 'Usage', to: paths.usage },
  { label: 'Settings', to: paths.settings },
]

const advanced = [{ label: 'Routes', to: paths.routes }]

const health: Record<GatewayHealth, { label: string; text: string; dot: string }> = {
  checking: { label: 'Checking gateway', text: 'text-nav-muted', dot: 'bg-nav-label' },
  healthy: { label: 'Gateway healthy', text: 'text-[#8FE0D8]', dot: 'bg-[#34C3B5]' },
  unreachable: { label: 'Gateway unreachable', text: 'text-[#FFB4AB]', dot: 'bg-[#FF7A6E]' },
}

interface SidebarProps {
  status: GatewayHealth
  /** Name of the current project. Left out until known. */
  project?: string
  /** Open alerts. Shown as a badge on Overview. */
  alerts?: number
  onSignOut: () => void
  signingOut?: boolean
  signOutError?: string
}

interface NavItem {
  label: string
  to: string
}

function NavGroup({ title, items, alerts }: { title: string; items: NavItem[]; alerts: number }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="px-3 pb-1.5 text-[11px] tracking-[1px] text-nav-label uppercase">{title}</span>
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {items.map((item) => (
          <li key={item.to}>
            <NavLink
              to={item.to}
              end={item.to === paths.overview}
              className={({ isActive }) =>
                cn(
                  'flex min-h-10 items-center gap-2.5 rounded-lg px-3 text-sm no-underline',
                  isActive
                    ? 'bg-nav-active font-semibold text-white hover:text-white'
                    : 'text-nav-text hover:text-white',
                )
              }
            >
              {({ isActive }) => (
                <>
                  <span
                    aria-hidden="true"
                    className={cn('size-1.5 rounded-full', isActive ? 'bg-accent' : 'bg-nav-dot')}
                  />
                  <span>{item.label}</span>
                  {item.to === paths.overview && alerts > 0 && (
                    <span
                      aria-label={`${alerts} open ${alerts === 1 ? 'alert' : 'alerts'}`}
                      className="ml-auto rounded-full bg-danger px-2 py-0.5 text-[11px] font-semibold text-white"
                    >
                      {alerts > 99 ? '99+' : alerts}
                    </span>
                  )}
                </>
              )}
            </NavLink>
          </li>
        ))}
      </ul>
    </div>
  )
}

export function Sidebar({ status, project, alerts = 0, onSignOut, signingOut, signOutError }: SidebarProps) {
  const state = health[status]
  return (
    <nav aria-label="Main" className="on-dark box-border flex h-full w-full flex-col gap-7 bg-ink px-4 py-6 text-nav-text">
      <div className="flex items-center gap-2.5 px-2">
        <Logo />
        <div className="flex flex-col">
          <span className="text-lg font-semibold tracking-[0.2px] text-white">Weir</span>
          <span className="text-xs text-nav-muted">AI Gateway</span>
        </div>
      </div>

      <NavGroup title="Workspace" items={items} alerts={alerts} />
      <NavGroup title="Advanced" items={advanced} alerts={alerts} />

      <div className="mt-auto flex flex-col gap-2">
        <div className="flex flex-col gap-3 rounded-[10px] bg-nav-panel px-3 py-3.5">
          {project && (
            <>
              <span className="text-xs text-nav-muted">Project</span>
              <span className="text-sm font-medium text-white">{project}</span>
            </>
          )}
          <span role="status" className={cn('inline-flex items-center gap-1.5 text-xs', state.text)}>
            <span aria-hidden="true" className={cn('size-2 rounded-full', state.dot)} />
            {state.label}
          </span>
        </div>
        <button
          type="button"
          onClick={onSignOut}
          disabled={signingOut}
          className="min-h-10 rounded-lg border-0 bg-transparent px-3 text-left font-[inherit] text-sm text-nav-text hover:bg-nav-panel hover:text-white disabled:opacity-60"
        >
          Sign out
        </button>
        {signOutError && (
          <span role="alert" className="px-3 text-xs text-[#FFB4AB]">
            {signOutError}
          </span>
        )}
      </div>
    </nav>
  )
}
