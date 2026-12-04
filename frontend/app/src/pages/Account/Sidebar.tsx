import { NavLink } from 'react-router-dom'
import { useSignOut } from '@clocess/shared/auth'

const SECTIONS = [
  { label: 'Servers', to: '/account/servers' },
  { label: 'Settings', to: '/account/profile' },
]

const TILE = 'block rounded-2xl border px-5 py-3 text-[17px] transition-colors'
const REST = 'border-line bg-raise text-ink-3 hover:text-ink'
const ON = 'border-transparent bg-fill text-on-fill'

/* phones: a bottom tab bar, every tab a third of the width */
const TAB = 'flex h-full items-center justify-center font-mono text-[15px] transition-colors'

/** md and up: a fixed left rail. Below md: the mark scrolls away on top and the sections
 *  plus log out sit in a bottom tab bar, so nothing has to fit across one 375px line */
export function Sidebar() {
  const signOut = useSignOut(`${import.meta.env.VITE_WEBSITE_URL}?leaving=1`)
  const home = `${import.meta.env.VITE_WEBSITE_URL}?leaving=1`

  return (
    <>
      <header className="px-pad pt-6 md:hidden">
        <a href={home} className="font-mark text-[40px] leading-none text-ink">
          clocess
        </a>
      </header>

      <nav
        aria-label="Account"
        className="fixed inset-y-0 left-0 z-20 hidden w-72 flex-col bg-ground px-6 py-10 md:flex"
      >
        <a href={home} className="mb-8 text-center font-mark text-[50px] leading-none text-ink">
          clocess
        </a>

        <ul className="flex flex-col gap-3">
          {SECTIONS.map(({ label, to }) => (
            <li key={label}>
              <NavLink to={to} className={({ isActive }) => `${TILE} ${isActive ? ON : REST}`}>
                {label}
              </NavLink>
            </li>
          ))}
        </ul>

        <button
          type="button"
          onClick={() => void signOut()}
          className="mt-auto rounded-xl border border-line px-4 py-2 text-center text-[15px] text-ink-2 transition-colors hover:bg-fill hover:text-on-fill"
        >
          log out
        </button>
      </nav>

      <nav
        aria-label="Account tabs"
        className="fixed inset-x-0 bottom-0 z-20 border-t border-line bg-ground pb-[env(safe-area-inset-bottom)] md:hidden"
      >
        <ul className="grid h-16 grid-cols-3">
          {SECTIONS.map(({ label, to }) => (
            <li key={label}>
              <NavLink
                to={to}
                className={({ isActive }) => `${TAB} ${isActive ? 'text-accent' : 'text-ink-3 hover:text-ink'}`}
              >
                {label.toLowerCase()}
              </NavLink>
            </li>
          ))}
          <li>
            <button type="button" onClick={() => void signOut()} className={`${TAB} w-full text-ink-3 hover:text-ink`}>
              log out
            </button>
          </li>
        </ul>
      </nav>
    </>
  )
}
