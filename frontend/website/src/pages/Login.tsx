import { useState } from 'react'
import { Link } from 'react-router-dom'
import { AuthFooter, AuthPage, Field, FormError, Status, useAuthSubmit, useSession } from '@clocess/shared/auth'
import { login } from '@clocess/shared/api'
import { Button } from '@clocess/shared/ui'

/** /signed-out is the same form, headed for a tab whose session died mid-use */
export function SignedOut() {
  return <Login signedOut />
}

export function Login({ signedOut = false }: { signedOut?: boolean }) {
  const { refresh } = useSession()

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')

  const { errors, pending, onSubmit } = useAuthSubmit(async () => {
    await login({ email, password })
    // the guard reads the provider, not the cookie, so it has to hear about this
    await refresh()
    window.location.href = `${import.meta.env.VITE_APP_URL}/account`
  })

  return (
    <AuthPage
      status={signedOut ? <Status tone="bad">invalid session</Status> : undefined}
      title={signedOut ? 'you were signed out' : 'sign in'}
      lead={
        signedOut
          ? 'sessions last 24 h and there is no refresh. your machines never stopped, only this browser lost its cookie.'
          : ''
      }
    >
      <form onSubmit={onSubmit} noValidate>
        {errors.form && <FormError>{errors.form}</FormError>}

        <div className="flex flex-col gap-5">
          <Field
            label="email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            autoComplete="email"
            error={errors.email}
          />
          <Field
            label="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            error={errors.password}
            aside={
              <Link
                to="/forgot-password"
                className="font-mono text-[12px] text-ink-3 transition-colors hover:text-ink"
              >
                forgot?
              </Link>
            }
          />
        </div>

        <Button type="submit" disabled={pending} className="mt-6 h-12 w-full justify-center font-mono disabled:opacity-60">
          {signedOut ? 'sign back in' : 'sign in'}
        </Button>
      </form>

      <AuthFooter>
        no account?{' '}
        <Link to="/register" className="text-ink transition-colors hover:text-ink-2">
          register
        </Link>
      </AuthFooter>
    </AuthPage>
  )
}
