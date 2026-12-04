import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Remote } from '@clocess/shared/api'
import { Servers } from './Servers'

const api = vi.hoisted(() => ({
  listRemotes: vi.fn<() => Promise<Remote[]>>(),
  getPairingKey: vi.fn<() => Promise<string>>(),
  addRemote: vi.fn<(r: unknown) => Promise<null>>(),
}))

vi.mock('@clocess/shared/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clocess/shared/api')>()),
  ...api,
}))

const NAS: Remote = { id: 1, host: 'nas.local', port: 2222, username: 'me', base_path: 'clocess' }

function renderPage() {
  return render(
    <MemoryRouter>
      <Servers />
    </MemoryRouter>,
  )
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('Servers page', () => {
  it('shows loading until the list arrives', () => {
    api.listRemotes.mockReturnValue(new Promise(() => {}))
    renderPage()
    expect(screen.getByRole('status')).toHaveTextContent('loading servers')
  })

  it('shows the empty state with a way to add a server', async () => {
    api.listRemotes.mockResolvedValue([])
    renderPage()
    expect(await screen.findByText(/no servers yet/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'add a server' })).toBeInTheDocument()
  })

  it('shows the error and retries', async () => {
    api.listRemotes.mockRejectedValueOnce(new Error('server down')).mockResolvedValueOnce([NAS])
    renderPage()
    expect(await screen.findByRole('alert')).toHaveTextContent('could not load your servers: server down')

    await userEvent.click(screen.getByRole('button', { name: 'try again' }))
    expect(await screen.findByRole('list', { name: 'servers' })).toHaveTextContent('nas.local')
    expect(api.listRemotes).toHaveBeenCalledTimes(2)
  })

  it('lists the real servers', async () => {
    api.listRemotes.mockResolvedValue([NAS, { ...NAS, id: 2, host: '10.0.0.7', port: 22 }])
    renderPage()
    const items = await screen.findAllByRole('listitem')
    expect(items).toHaveLength(2)
    expect(items[0]).toHaveTextContent('me@nas.local:2222 clocess')
    expect(items[1]).toHaveTextContent('me@10.0.0.7:22 clocess')
  })

  it('pairs a server: key, script and manual tabs, live check, then the list reloads', async () => {
    const user = userEvent.setup()
    api.listRemotes.mockResolvedValueOnce([]).mockResolvedValueOnce([NAS])
    api.getPairingKey.mockResolvedValue('ssh-ed25519 AAAA clocess')
    let finish: (v: null) => void = () => {}
    api.addRemote.mockReturnValue(new Promise((r) => (finish = r)))

    renderPage()
    await user.click(await screen.findByRole('button', { name: 'add a server' }))

    // setup script tab is first and carries the key
    expect(await screen.findByText(/grep -qxF 'ssh-ed25519 AAAA clocess'/)).toBeInTheDocument()
    await user.click(screen.getByRole('tab', { name: 'manual' }))
    expect(screen.getByText('ssh-ed25519 AAAA clocess')).toBeInTheDocument()

    const check = screen.getByRole('button', { name: 'check connection' })
    expect(check).toBeDisabled()
    await user.type(screen.getByLabelText('host'), 'nas.local')
    await user.clear(screen.getByLabelText('ssh port'))
    await user.type(screen.getByLabelText('ssh port'), '2222')
    await user.type(screen.getByLabelText('ssh user'), 'me')
    await user.click(check)

    expect(screen.getByRole('status')).toHaveTextContent('checking connection')
    expect(api.addRemote).toHaveBeenCalledWith({
      host: 'nas.local',
      host_user: 'me',
      host_port: 2222,
      base_path: 'clocess',
      public_key: 'ssh-ed25519 AAAA clocess',
    })

    finish(null)
    expect(await screen.findByText('connected')).toBeInTheDocument()
    await waitFor(() => expect(screen.getByRole('list', { name: 'servers' })).toHaveTextContent('nas.local'))
  })

  it('returns to the form with the reason when the check fails', async () => {
    const user = userEvent.setup()
    api.listRemotes.mockResolvedValue([])
    api.getPairingKey.mockResolvedValue('k')
    api.addRemote.mockRejectedValue(new Error('bad request'))

    renderPage()
    await user.click(await screen.findByRole('button', { name: 'add a server' }))
    await screen.findByText(/grep -qxF 'k'/)
    await user.type(screen.getByLabelText('host'), 'h')
    await user.type(screen.getByLabelText('ssh user'), 'u')
    await user.click(screen.getByRole('button', { name: 'check connection' }))

    expect(await screen.findByText(/could not connect: bad request/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'check connection' })).toBeEnabled()
  })
})
