import type { ReactNode } from 'react'
import type { Remote } from '@clocess/shared/api'
import type { RemotesStatus } from './useRemotes'

interface ServerListProps {
  remotes: Remote[]
  status: RemotesStatus
  error: string | null
  onRetry: () => void
  /** what an empty list offers, the servers page puts its add button here */
  empty?: ReactNode
}

const NOTE = 'font-mono text-[15px] text-ink-3'

/** loading, failed, empty or the rows; the settings card and the servers page share it */
export function ServerList({ remotes, status, error, onRetry, empty }: ServerListProps) {
  if (status === 'loading') {
    return (
      <p role="status" className={NOTE}>
        loading servers
      </p>
    )
  }

  if (status === 'failed') {
    return (
      <div role="alert" className="flex flex-wrap items-baseline gap-x-4 gap-y-2 font-mono text-[15px]">
        <span className="text-red-500">could not load your servers: {error}</span>
        <button type="button" onClick={onRetry} className="text-ink transition-colors hover:text-ink-2">
          try again
        </button>
      </div>
    )
  }

  if (remotes.length === 0) {
    return (
      <div className="flex flex-col items-start gap-4">
        <p className={NOTE}>no servers yet. pair one and your files land in a folder on it.</p>
        {empty}
      </div>
    )
  }

  return (
    <ul aria-label="servers" className="-mt-2 divide-y divide-line">
      {remotes.map((r) => (
        <li
          key={r.id}
          className="grid min-w-0 grid-cols-[10px_minmax(0,1fr)] items-center gap-x-4 gap-y-1 py-4 font-mono text-[15px] sm:grid-cols-[10px_minmax(0,1fr)_minmax(0,1fr)]"
        >
          <span className="h-2 w-2 rounded-full bg-accent" aria-hidden />
          <span className="truncate text-ink">{r.host}</span>
          <span className="col-start-2 truncate text-[14px] text-ink-2 sm:col-start-auto sm:text-[15px]">
            {r.username}@{r.host}:{r.port} {r.base_path}
          </span>
        </li>
      ))}
    </ul>
  )
}
