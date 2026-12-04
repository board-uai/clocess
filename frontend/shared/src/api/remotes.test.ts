import { afterEach, describe, expect, it, vi } from 'vitest'
import { uploadFile } from './files'
import { addRemote, deactivateRemote, deleteRemote, getPairingKey, listRemotes, setupScript } from './remotes'

function respond(body: string, status = 200) {
  const fetchMock = vi.fn(async () => new Response(body, { status }))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const call = (fetchMock: ReturnType<typeof respond>) => fetchMock.mock.calls[0] as unknown as [string, RequestInit]

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('remotes api', () => {
  it('lists the servers from get_remotes', async () => {
    const row = { id: 1, host: 'nas.local', port: 22, username: 'me', base_path: 'clocess' }
    const fetchMock = respond(JSON.stringify({ remotes: [row] }))
    await expect(listRemotes()).resolves.toEqual([row])
    expect(call(fetchMock)[0]).toBe('/api/remote/get_remotes')
  })

  it('turns a null list into an empty one', async () => {
    respond('{"remotes":null}')
    await expect(listRemotes()).resolves.toEqual([])
  })

  it('returns the trimmed pairing key from get_key', async () => {
    const fetchMock = respond(JSON.stringify({ publicClientKey: 'ssh-ed25519 AAAA test\n' }))
    await expect(getPairingKey()).resolves.toBe('ssh-ed25519 AAAA test')
    expect(call(fetchMock)[0]).toBe('/api/remote/get_key')
  })

  it('posts the new server to add_remote with the backend field names', async () => {
    const fetchMock = respond('')
    const remote = { host: 'h', host_user: 'u', host_port: 2222, base_path: 'p', public_key: 'k' }
    await addRemote(remote)
    const [url, init] = call(fetchMock)
    expect(url).toBe('/api/remote/add_remote')
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual(remote)
  })

  it('deactivates and deletes by remote_id', async () => {
    let fetchMock = respond('')
    await deactivateRemote(4)
    expect(call(fetchMock)[0]).toBe('/api/remote/deactivate')
    expect(call(fetchMock)[1].body).toBe('{"remote_id":4}')

    fetchMock = respond('')
    await deleteRemote(5)
    expect(call(fetchMock)[0]).toBe('/api/remote/delete')
    expect(call(fetchMock)[1].body).toBe('{"remote_id":5}')
  })
})

describe('uploadFile', () => {
  it('sends the file and the target remote_id as multipart', async () => {
    const fetchMock = respond('{"file_id":9,"file_path":"x"}')
    const file = new File(['hi'], 'a.txt')
    await expect(uploadFile(file, 7)).resolves.toEqual({ file_id: 9, file_path: 'x' })
    const [url, init] = call(fetchMock)
    expect(url).toBe('/api/file/upload')
    const form = init.body as FormData
    expect(form.get('remote_id')).toBe('7')
    expect((form.get('file') as File).name).toBe('a.txt')
    // the browser sets the multipart boundary itself
    expect(init.headers).toBeUndefined()
  })
})

describe('setupScript', () => {
  it('authorises the key once and creates the folder from home', () => {
    const line = setupScript('ssh-ed25519 AAAA clocess', 'clocess')
    expect(line).toContain(`grep -qxF 'ssh-ed25519 AAAA clocess' ~/.ssh/authorized_keys`)
    expect(line).toContain(`echo 'ssh-ed25519 AAAA clocess' >> ~/.ssh/authorized_keys`)
    expect(line.endsWith(`cd ~ && mkdir -p 'clocess'`)).toBe(true)
  })

  it('keeps a quote in the folder from breaking out of the shell string', () => {
    expect(setupScript('k', "a'; rm -rf ~; '")).toContain(`mkdir -p 'a'\\''; rm -rf ~; '\\'''`)
  })

  it('skips the folder step when no folder is given', () => {
    expect(setupScript('k', '  ')).not.toContain('mkdir -p \'')
  })
})
