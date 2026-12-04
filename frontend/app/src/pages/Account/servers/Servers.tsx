import { useState } from 'react'
import { Button } from '@clocess/shared/ui'
import { Panel } from '@/pages/Account/settings/Panel'
import { AddServer } from './AddServer'
import { ServerList } from './ServerList'
import { useRemotes } from './useRemotes'

/** the account home: the user's own servers, and the way to pair another */
export function Servers() {
  const { remotes, status, error, reload } = useRemotes()
  const [adding, setAdding] = useState(false)

  const addButton = (
    <Button onClick={() => setAdding(true)} className="font-mono">
      add a server
    </Button>
  )

  return (
    <section className="flex min-w-0 max-w-[1340px] flex-col gap-10">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h1 className="text-[clamp(40px,5vw,64px)] leading-none font-light tracking-[-0.02em] text-ink">
          your servers
        </h1>
        {!adding && status === 'ready' && remotes.length > 0 && addButton}
      </div>

      {adding && (
        <Panel title="pair a server">
          <AddServer onAdded={() => void reload()} onCancel={() => setAdding(false)} />
        </Panel>
      )}

      <Panel title="servers">
        <ServerList
          remotes={remotes}
          status={status}
          error={error}
          onRetry={() => void reload()}
          empty={adding ? undefined : addButton}
        />
      </Panel>
    </section>
  )
}
