import { createContext, useContext } from 'react'
import type { User } from '../api'

/** checking is the gap before the first /user/me comes back */
export type SessionStatus = 'checking' | 'in' | 'out'

export interface Session {
  user: User | null
  status: SessionStatus
  /** re-asks the server, the cookie can change without react ever seeing it */
  refresh: () => Promise<void>
}

const HAD_SESSION_KEY = 'clocess:had-session'

/** this tab was signed in, so a lost session lands on "you were signed out", not on sign in.
 *  sessionStorage is per origin, the app keeps it; no email is stored or sent anywhere. */
export const hadSession = () => sessionStorage.getItem(HAD_SESSION_KEY) === '1'

export const markSession = () => sessionStorage.setItem(HAD_SESSION_KEY, '1')

/** a deliberate exit, the next guarded page goes to sign in, not to signed out */
export const forgetSession = () => sessionStorage.removeItem(HAD_SESSION_KEY)

/** where the guard sends a tab with no session: back to "you were signed out" if it had one */
export const signInUrl = (websiteUrl: string) => `${websiteUrl}/${hadSession() ? 'signed-out' : 'login'}`

export const SessionCtx = createContext<Session | null>(null)

export function useSession() {
  const session = useContext(SessionCtx)
  if (!session) throw new Error('useSession is only valid under AuthProvider')
  return session
}
