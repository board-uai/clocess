import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { addRemote, getPairingKey, setupScript } from '@clocess/shared/api'
import { Field, FormError, Status } from '@clocess/shared/auth'
import { Button } from '@clocess/shared/ui'

type Tab = 'script' | 'manual'
type Step = 'form' | 'checking' | 'connected'

const reason = (e: unknown) => (e instanceof Error ? e.message : 'could not reach clocess')

const TAB = 'rounded-lg px-4 py-2 font-mono text-[14px] transition-colors'
const CODE =
  'block max-w-full overflow-x-auto rounded-lg border border-line bg-ground px-4 py-3 font-mono text-[13px] leading-relaxed break-all whitespace-pre-wrap text-ink'

function Copy({ text }: { text: string }) {
  const [copied, setCopied] = useState(false)
  return (
    <button
      type="button"
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(() => setCopied(true))
      }}
      className="font-mono text-[13px] text-ink-3 transition-colors hover:text-ink"
    >
      {copied ? 'copied' : 'copy'}
    </button>
  )
}

/** pairing: get a fresh key, authorise it on the server (script or by hand), then let the
 *  backend dial in. add_remote is the live check: it connects over SSH and writes a probe
 *  file in the folder before it saves anything. */
export function AddServer({ onAdded, onCancel }: { onAdded: () => void; onCancel: () => void }) {
  const [key, setKey] = useState<string | null>(null)
  const [keyError, setKeyError] = useState<string | null>(null)
  const [keyAsk, setKeyAsk] = useState(0)

  const [tab, setTab] = useState<Tab>('script')
  const [step, setStep] = useState<Step>('form')
  const [checkError, setCheckError] = useState<string | null>(null)

  const [host, setHost] = useState('')
  const [port, setPort] = useState('22')
  const [user, setUser] = useState('')
  const [folder, setFolder] = useState('clocess')

  /* the key lives 10 minutes in the session; asking again replaces it */
  useEffect(() => {
    let alive = true
    getPairingKey().then(
      (k) => {
        if (!alive) return
        setKey(k)
        setKeyError(null)
      },
      (e: unknown) => {
        if (alive) setKeyError(reason(e))
      },
    )
    return () => {
      alive = false
    }
  }, [keyAsk])

  function newKey() {
    setKey(null)
    setKeyError(null)
    setCheckError(null)
    setKeyAsk((n) => n + 1)
  }

  const portNumber = Number(port)
  const filled =
    host.trim() !== '' && user.trim() !== '' && folder.trim() !== '' && Number.isInteger(portNumber) && portNumber > 0 && portNumber < 65536

  async function check(e: FormEvent) {
    e.preventDefault()
    if (!key || !filled) return
    setCheckError(null)
    setStep('checking')
    try {
      await addRemote({
        host: host.trim(),
        host_user: user.trim(),
        host_port: portNumber,
        base_path: folder.trim(),
        public_key: key,
      })
      setStep('connected')
      onAdded()
    } catch (err) {
      setCheckError(reason(err))
      setStep('form')
    }
  }

  if (step === 'checking') {
    return (
      <div role="status" className="flex flex-col gap-3">
        <Status tone="ok">checking connection</Status>
        <p className="font-mono text-[14px] break-all text-ink-2">
          dialing {user.trim()}@{host.trim()}:{portNumber} over SSH and writing a test file in {folder.trim()}
        </p>
      </div>
    )
  }

  if (step === 'connected') {
    return (
      <div className="flex flex-col items-start gap-4">
        <Status tone="ok">connected</Status>
        <p className="font-mono text-[14px] break-all text-ink-2">
          {host.trim()} is paired, files you upload to it land in {folder.trim()}.
        </p>
        <Button variant="ghost" onClick={onCancel} className="px-0!">
          close
        </Button>
      </div>
    )
  }

  const script = key ? setupScript(key, folder) : ''

  return (
    <form onSubmit={check} noValidate className="flex min-w-0 flex-col gap-6">
      {checkError && (
        <FormError>
          could not connect: {checkError}. check the key is authorised for {user.trim() || 'that user'}, the port is
          open and the folder is writable. a key is valid for 10 minutes,{' '}
          <button type="button" onClick={newKey} className="underline">
            get a new key
          </button>
          .
        </FormError>
      )}

      <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
        <Field label="host" value={host} onChange={(e) => setHost(e.target.value)} placeholder="203.0.113.7" autoComplete="off" />
        <Field label="ssh port" value={port} onChange={(e) => setPort(e.target.value)} inputMode="numeric" autoComplete="off" />
        <Field label="ssh user" value={user} onChange={(e) => setUser(e.target.value)} placeholder="clocess" autoComplete="off" />
        <Field
          label="folder"
          value={folder}
          onChange={(e) => setFolder(e.target.value)}
          hint="relative paths start in the user's home"
          autoComplete="off"
        />
      </div>

      <div role="tablist" aria-label="how to authorise the key" className="flex flex-wrap gap-2">
        {(['script', 'manual'] as const).map((t) => (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={tab === t}
            onClick={() => setTab(t)}
            className={`${TAB} ${tab === t ? 'bg-fill text-on-fill' : 'border border-line text-ink-3 hover:text-ink'}`}
          >
            {t === 'script' ? 'setup script' : 'manual'}
          </button>
        ))}
      </div>

      <div role="tabpanel" className="flex min-w-0 flex-col gap-3">
        {keyError && (
          <p role="alert" className="font-mono text-[14px] text-red-500">
            could not get a pairing key: {keyError}.{' '}
            <button type="button" onClick={newKey} className="text-ink underline">
              try again
            </button>
          </p>
        )}
        {!key && !keyError && <p className="font-mono text-[14px] text-ink-3">getting a pairing key</p>}

        {key && tab === 'script' && (
          <>
            <div className="flex items-baseline justify-between gap-4">
              <p className="font-mono text-[14px] text-ink-2">run this once on the server, as the ssh user:</p>
              <Copy text={script} />
            </div>
            <code className={CODE}>{script}</code>
          </>
        )}

        {key && tab === 'manual' && (
          <>
            <ol className="flex list-decimal flex-col gap-1 pl-5 font-mono text-[14px] text-ink-2">
              <li>log in to the server as the ssh user</li>
              <li>add the key below as one line to ~/.ssh/authorized_keys (mode 600, ~/.ssh mode 700)</li>
              <li>create the folder and make sure that user can write to it</li>
            </ol>
            <div className="flex items-baseline justify-between gap-4">
              <p className="font-mono text-[14px] text-ink-2">public key</p>
              <Copy text={key} />
            </div>
            <code className={CODE}>{key}</code>
          </>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-4">
        <button
          type="submit"
          disabled={!key || !filled}
          className="rounded-md bg-fill px-7 py-2 text-[17px] text-on-fill disabled:opacity-50"
        >
          check connection
        </button>
        <Button variant="quiet" onClick={onCancel}>
          cancel
        </Button>
      </div>
    </form>
  )
}
