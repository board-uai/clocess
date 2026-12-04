import { Outlet } from 'react-router-dom'
import { Sidebar } from './Sidebar'

/** the rail is fixed from md up, so the column holds its width open; below md the bottom
 *  tab bar is fixed, so the column keeps room under the last card */
export function Account() {
  return (
    <div className="relative z-10 min-h-svh bg-ground text-ink">
      <Sidebar />

      <main className="min-w-0 pb-16 md:pb-0 md:pl-72">
        <div className="min-w-0 px-pad pt-10 pb-24">
          <Outlet />
        </div>
      </main>
    </div>
  )
}
