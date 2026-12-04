import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, SESSION_LOST, get, json } from './client'

function respond(status: number, body: string) {
  const fetchMock = vi.fn(async () => new Response(body, { status }))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('api client', () => {
  it('prefixes /api and always sends the cookie', async () => {
    const fetchMock = respond(200, '{"ok":true}')
    await expect(get('/user/me')).resolves.toEqual({ ok: true })
    expect(fetchMock).toHaveBeenCalledWith('/api/user/me', expect.objectContaining({ credentials: 'include' }))
  })

  it('sends json bodies with a json content type', async () => {
    const fetchMock = respond(200, '')
    await expect(json('POST', '/remote/delete', { remote_id: 3 })).resolves.toBeNull()
    const [, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect(init.method).toBe('POST')
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(init.body).toBe('{"remote_id":3}')
  })

  it('throws ApiError with the echo message and status', async () => {
    respond(400, '{"message":"bad request"}')
    const err = await get('/remote/get_remotes').catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toMatchObject({ message: 'bad request', status: 400 })
  })

  it('falls back to a generic message when the body is not json', async () => {
    respond(502, '<html>bad gateway</html>')
    await expect(get('/x')).rejects.toMatchObject({ message: 'request failed (502)', status: 502 })
  })

  it('announces a lost session on 401', async () => {
    respond(401, '{"message":"invalid session"}')
    const lost = vi.fn()
    window.addEventListener(SESSION_LOST, lost)
    await expect(get('/remote/get_remotes')).rejects.toMatchObject({ status: 401 })
    window.removeEventListener(SESSION_LOST, lost)
    expect(lost).toHaveBeenCalledOnce()
  })
})
