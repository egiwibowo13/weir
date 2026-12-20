import { NavLink } from 'react-router'
import type { GatewayHealth } from '../api'
import { cn } from '../cn'
import { paths } from '../paths'
import {
  Sidebar as SidebarRoot,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
} from '../ui/sidebar'
import { Logo } from './Logo'

const items = [
  { label: 'Overview', to: paths.overview },
  { label: 'Applications', to: paths.applications },
  { label: 'Policies', to: paths.policies },
  { label: 'Detectors', to: paths.detectors },
  { label: 'Activity', to: paths.activity },
  { label: 'Usage', to: paths.usage },
  { label: 'Settings', to: paths.settings },
]

const advanced = [{ label: 'Models', to: paths.providers }]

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
    <SidebarGroup className="p-0">
      <SidebarGroupLabel className="px-3 text-[11px] tracking-[1px] text-nav-label uppercase">{title}</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          {items.map((item) => (
            <SidebarMenuItem key={item.to}>
              <NavLink to={item.to} end={item.to === paths.overview}>
                {({ isActive }) => (
                  <SidebarMenuButton
                    asChild
                    isActive={isActive}
                    className="h-10 gap-2.5 px-3 text-sm text-nav-text hover:text-white data-[active=true]:font-semibold"
                  >
                    <span>
                      <span
                        aria-hidden="true"
                        className={cn('size-1.5 flex-none rounded-full', isActive ? 'bg-nav-accent' : 'bg-nav-dot')}
                      />
                      <span>{item.label}</span>
                    </span>
                  </SidebarMenuButton>
                )}
              </NavLink>
              {item.to === paths.overview && alerts > 0 && (
                <SidebarMenuBadge
                  aria-label={`${alerts} open ${alerts === 1 ? 'alert' : 'alerts'}`}
                  className="top-2.5 right-3 rounded-full bg-danger px-2 text-[11px] font-semibold text-white"
                >
                  {alerts > 99 ? '99+' : alerts}
                </SidebarMenuBadge>
              )}
            </SidebarMenuItem>
          ))}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  )
}

/** The main navigation. Render it inside a SidebarProvider. It becomes a drawer on a narrow window. */
export function Sidebar({ status, project, alerts = 0, onSignOut, signingOut, signOutError }: SidebarProps) {
  const state = health[status]
  return (
    <SidebarRoot className="on-dark border-0">
      <nav aria-label="Main" className="flex min-h-0 flex-1 flex-col">
      <SidebarHeader className="px-4 pt-6">
        <div className="flex items-center gap-2.5 px-2">
          <Logo />
          <div className="flex flex-col">
            <span className="text-lg font-semibold tracking-[0.2px] text-white">Weir</span>
            <span className="text-xs text-nav-muted">AI Gateway</span>
          </div>
        </div>
      </SidebarHeader>
      <SidebarContent className="gap-7 px-4 py-4">
        <NavGroup title="Workspace" items={items} alerts={alerts} />
        <NavGroup title="Advanced" items={advanced} alerts={alerts} />
      </SidebarContent>
      <SidebarFooter className="gap-2 px-4 pb-6">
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
      </SidebarFooter>
      </nav>
    </SidebarRoot>
  )
}

export { SidebarInset, SidebarProvider, SidebarTrigger } from '../ui/sidebar'
