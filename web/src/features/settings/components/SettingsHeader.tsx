import { NavLink } from 'react-router'
import { cn } from '../../../shared/cn'
import { paths } from '../../../shared/paths'
import { adminsPath } from '../paths'

const tabs = [
  { label: 'General', to: paths.settings },
  { label: 'Admins', to: adminsPath },
]

export function SettingsHeader({ subtitle }: { subtitle?: string }) {
  return (
    <header className="flex flex-col gap-3">
      <h1 className="m-0 text-[26px] font-semibold">Settings</h1>
      <nav aria-label="Settings sections" className="flex gap-1 border-b border-line">
        {tabs.map((tab) => (
          <NavLink
            key={tab.to}
            to={tab.to}
            end
            className={({ isActive }) =>
              cn(
                '-mb-px px-3.5 py-2.5 text-sm no-underline',
                isActive ? 'border-b-2 border-primary font-semibold text-ink' : 'text-muted',
              )
            }
          >
            {tab.label}
          </NavLink>
        ))}
      </nav>
      {subtitle && <p className="m-0 text-sm text-muted">{subtitle}</p>}
    </header>
  )
}
