import { useState, type FormEvent } from 'react'
import { useNavigate, useParams } from 'react-router'
import { errorMessage } from '../../../shared/api'
import { Button, Field, Logo } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useAcceptInvite } from '../api'

export function AcceptInvitePage() {
  const { token = '' } = useParams()
  const navigate = useNavigate()
  const accept = useAcceptInvite(token, () => void navigate(paths.overview, { replace: true }))
  const [error, setError] = useState<string>()

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const name = String(form.get('name')).trim()
    const password = String(form.get('password'))
    if (!name) return setError('Enter your name')
    if (password.length < 12) return setError('Use at least 12 characters')
    if (password.length > 128) return setError('Use at most 128 characters')
    if (password !== String(form.get('confirm'))) return setError('The passwords do not match')
    setError(undefined)
    accept.mutate({ name, password })
  }

  const message = error ?? (accept.isError ? errorMessage(accept.error) : undefined)

  return (
    <main className="flex min-h-screen items-center justify-center px-6 py-12">
      <title>Join Weir</title>
      <form noValidate onSubmit={submit} className="flex w-full max-w-[380px] flex-col gap-[18px]">
        <div className="flex items-center gap-3">
          <Logo size={36} />
          <span className="text-[22px] font-semibold">Weir</span>
        </div>
        <div className="flex flex-col gap-1.5">
          <h1 className="m-0 text-[26px] font-semibold">Join Weir</h1>
          <p className="m-0 text-sm text-muted">Choose a name and a password to accept your invite</p>
        </div>
        <Field placeholder="Your name" label="Name" name="name" size="lg" autoComplete="name" />
        <Field placeholder="At least 12 characters" label="Password" name="password" type="password" size="lg" autoComplete="new-password" hint="At least 12 characters" />
        <Field placeholder="Repeat the password" label="Confirm password" name="confirm" type="password" size="lg" autoComplete="new-password" />
        {message && (
          <p role="alert" className="m-0 text-[13px] text-danger">
            {message}
          </p>
        )}
        <Button type="submit" variant="primary" size="lg" disabled={accept.isPending}>
          {accept.isPending ? 'Joining…' : 'Join Weir'}
        </Button>
      </form>
    </main>
  )
}
