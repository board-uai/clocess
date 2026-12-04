import { useCallback, useEffect, useState } from 'react'
import { listRemotes } from '@clocess/shared/api'
import type { Remote } from '@clocess/shared/api'

export type RemotesStatus = 'loading' | 'ready' | 'failed'

const reason = (e: unknown) => (e instanceof Error ? e.message : 'could not reach the server')

/** the user's servers as the backend lists them, re-asked after every change */
export function useRemotes() {
  const [remotes, setRemotes] = useState<Remote[]>([])
  const [status, setStatus] = useState<RemotesStatus>('loading')
  const [error, setError] = useState<string | null>(null)

  const reload = useCallback(async () => {
    setStatus('loading')
    try {
      setRemotes(await listRemotes())
      setError(null)
      setStatus('ready')
    } catch (e) {
      setError(reason(e))
      setStatus('failed')
    }
  }, [])

  /* the first ask lands in a callback, never straight into the effect body */
  useEffect(() => {
    let alive = true
    listRemotes().then(
      (rows) => {
        if (!alive) return
        setRemotes(rows)
        setStatus('ready')
      },
      (e: unknown) => {
        if (!alive) return
        setError(reason(e))
        setStatus('failed')
      },
    )
    return () => {
      alive = false
    }
  }, [])

  return { remotes, status, error, reload }
}
