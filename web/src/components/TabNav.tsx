import { NavLink } from 'react-router'

/**
 * Tabs of a page, one route each. Focus stays on the tab after switching
 * (data-keep-focus), instead of moving to the heading.
 */
export function TabNav({ label, tabs }: { label: string; tabs: { to: string; label: string; end?: boolean }[] }) {
  return (
    <nav aria-label={label} data-keep-focus>
      <ul className="flex flex-wrap gap-2">
        {tabs.map((tab) => (
          <li key={tab.to}>
            <NavLink
              to={tab.to}
              end={tab.end}
              className="inline-flex min-h-control items-center rounded-full border border-slate-500 px-4 font-medium text-slate-800 hover:bg-slate-100 aria-[current=page]:border-brand-700 aria-[current=page]:bg-brand-700 aria-[current=page]:text-white dark:text-slate-100 dark:hover:bg-slate-800 dark:aria-[current=page]:border-brand-100 dark:aria-[current=page]:bg-brand-100 dark:aria-[current=page]:text-brand-800"
            >
              {tab.label}
            </NavLink>
          </li>
        ))}
      </ul>
    </nav>
  )
}
