import { useNavigate } from 'react-router-dom'
import { logout } from '../api'
import { forgetSession, useSession } from './session'

export function useSignOut(leaveTo?: string) {
  const navigate = useNavigate()
  const { refresh } = useSession()

  return async function signOut() {
    // chosen exit: the guard must send this tab to sign in, not to "you were signed out"
    forgetSession()
    try {
      await logout()
    } finally {
      if (leaveTo) {
        window.location.href = leaveTo
        return
      }
      navigate('/', { replace: true })
      await refresh()
    }
  }
}
