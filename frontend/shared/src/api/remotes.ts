import { get, json } from './client'

/** one of the user's own servers, as GET /remote/get_remotes lists it (active ones only) */
export interface Remote {
  id: number
  host: string
  port: number
  username: string
  base_path: string
}

/** what POST /remote/add_remote takes; public_key must be the one get_key just handed out */
export interface NewRemote {
  host: string
  host_user: string
  host_port: number
  base_path: string
  public_key: string
}

/** the handler wraps the rows, and a user with no servers gets null, not [] */
export async function listRemotes() {
  const { remotes } = await get<{ remotes: Remote[] | null }>('/remote/get_remotes')
  return remotes ?? []
}

/** a fresh keypair per pairing; the private half stays in the server session for 10 minutes */
export async function getPairingKey() {
  const { publicClientKey } = await get<{ publicClientKey: string }>('/remote/get_key')
  return publicClientKey.trim()
}

/** the backend dials the server over SSH and writes a probe file under base_path before it
 *  saves anything, so this call is also the connection check */
export const addRemote = (remote: NewRemote) => json<null>('POST', '/remote/add_remote', remote)

export const deactivateRemote = (remote_id: number) =>
  json<null>('POST', '/remote/deactivate', { remote_id })

export const deleteRemote = (remote_id: number) => json<null>('POST', '/remote/delete', { remote_id })

/** single-quoted for sh, so a key or path can never break out of the quotes */
const shellQuote = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`

/** the one-line setup, run as the SSH user on the server: authorise the key once and create
 *  the storage folder. A relative folder is taken from the home directory, as SFTP does. */
export function setupScript(publicKey: string, basePath: string) {
  const key = shellQuote(publicKey.trim())
  const dir = basePath.trim()
  const authorise =
    `mkdir -p ~/.ssh && chmod 700 ~/.ssh && ` +
    `(grep -qxF ${key} ~/.ssh/authorized_keys 2>/dev/null || echo ${key} >> ~/.ssh/authorized_keys) && ` +
    `chmod 600 ~/.ssh/authorized_keys`
  return dir ? `${authorise} && cd ~ && mkdir -p ${shellQuote(dir)}` : authorise
}
