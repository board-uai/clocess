import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { Sidebar } from './Sidebar'

const logout = vi.hoisted(() => vi.fn(async () => null))
vi.mock('@clocess/shared/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clocess/shared/api')>()),
  logout,
}))
vi.mock('@clocess/shared/auth', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@clocess/shared/auth')>()),
  useSignOut: () => logout,
}))

describe('account navigation', () => {
  it('has a phone tab bar with servers, settings and log out', async () => {
    render(
      <MemoryRouter initialEntries={['/account/servers']}>
        <Sidebar />
      </MemoryRouter>,
    )

    const tabs = screen.getByRole('navigation', { name: 'Account tabs' })
    expect(tabs).toHaveClass('fixed', 'bottom-0', 'md:hidden')
    expect(within(tabs).getByRole('link', { name: 'servers' })).toHaveAttribute('href', '/account/servers')
    expect(within(tabs).getByRole('link', { name: 'settings' })).toHaveAttribute('href', '/account/profile')

    await userEvent.click(within(tabs).getByRole('button', { name: 'log out' }))
    expect(logout).toHaveBeenCalledOnce()
  })

  it('keeps the left rail for md and up, with no dashboard entry', () => {
    render(
      <MemoryRouter>
        <Sidebar />
      </MemoryRouter>,
    )
    const rail = screen.getByRole('navigation', { name: 'Account' })
    expect(rail).toHaveClass('hidden', 'md:flex')
    expect(within(rail).queryByText(/dashboard/i)).toBeNull()
    expect(within(rail).getByRole('button', { name: 'log out' })).toBeInTheDocument()
  })
})
