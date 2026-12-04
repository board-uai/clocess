import { Link } from 'react-router-dom'
import { ServerList, useRemotes } from '@/pages/Account/servers'
import { Panel } from './Panel'

/** the servers clocess holds a key for, straight from the backend */
export function MachineCredentials() {
  const { remotes, status, error, reload } = useRemotes()

  return (
    <Panel title="machine credentials">
      <ServerList
        remotes={remotes}
        status={status}
        error={error}
        onRetry={() => void reload()}
        empty={
          <Link to="/account/servers" className="font-mono text-[15px] text-ink transition-colors hover:text-ink-2">
            pair a server
          </Link>
        }
      />
    </Panel>
  )
}
