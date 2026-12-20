import type { FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { errorMessage, useSetupStatus } from '../../shared/api'
import { Button, Field, Logo } from '../../shared/components'
import { paths } from '../../shared/paths'
import { useLogin } from './api'

export function LoginPage() {
  const navigate = useNavigate()
  const status = useSetupStatus()
  const login = useLogin(() => void navigate(paths.overview, { replace: true }))

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    login.mutate({ email: String(form.get('email')), password: String(form.get('password')) })
  }

  return (
    <div className="flex min-h-screen flex-wrap">
      <title>Sign in to Weir</title>
      <section
        aria-label="About Weir"
        className="on-dark box-border flex flex-[1_1_420px] flex-col justify-between gap-12 bg-ink p-6 text-nav-text sm:p-14"
      >
        <div className="flex items-center gap-3">
          <Logo size={36} />
          <span className="text-[22px] font-semibold text-white">Weir</span>
        </div>
        <div className="flex max-w-[460px] flex-col gap-5">
          <h1 className="m-0 text-[40px] leading-[1.15] font-semibold text-white">Let AI in. Keep your data in check.</h1>
          <p className="m-0 text-base leading-[1.6]">
            Weir sits between your apps and every AI model. It controls what goes in, where it is processed, and keeps
            proof of every decision.
          </p>
        </div>
        <div className="flex flex-wrap gap-6 text-[13px] text-nav-muted">
          <span>Open source, Apache 2.0</span>
          <span>Self hosted</span>
          <span>OpenAI compatible</span>
        </div>
      </section>

      <section
        aria-labelledby="signin"
        className="box-border flex flex-[1_1_420px] items-center justify-center px-6 py-12"
      >
        <form onSubmit={submit} className="flex w-full max-w-[380px] flex-col gap-[18px]">
          <div className="flex flex-col gap-1.5">
            <h2 id="signin" className="m-0 text-[26px] font-semibold">
              Sign in
            </h2>
            <p className="m-0 text-sm text-muted">Use the admin account for this Weir server</p>
          </div>
          <Field
            label="Email"
            name="email"
            type="email"
            size="lg"
            autoComplete="username"
            placeholder="you@company.com"
            required
          />
          <Field placeholder="Your password" label="Password" name="password" type="password" size="lg" autoComplete="current-password" required />
          {login.isError && (
            <p role="alert" className="m-0 text-[13px] text-danger">
              {errorMessage(login.error)}
            </p>
          )}
          <Button type="submit" variant="primary" size="lg" disabled={login.isPending}>
            {login.isPending ? 'Signing in…' : 'Sign in'}
          </Button>
          <div className="flex flex-col gap-2 border-t border-line pt-4 text-[13px] text-muted">
            {/* Setup works only until the first admin exists. */}
            {(status.data?.needs_setup || status.isError) && (
              <span>
                First time on this server?{' '}
                <Link to={paths.setup} className="font-medium">
                  Set up Weir
                </Link>
              </span>
            )}
            <span>
              Forgot your password? Ask another admin, or reset it with{' '}
              <code className="font-mono text-ink">weir admin reset</code>
            </span>
          </div>
        </form>
      </section>
    </div>
  )
}
