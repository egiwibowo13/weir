import type { FormEvent } from 'react'
import { Link } from 'react-router'
import { ApiError } from '../../shared/api'
import { Button, Field } from '../../shared/components'
import { paths } from '../../shared/paths'
import { useCreateAdmin } from './api'
import { StepError, StepFooter, StepHeading } from './Step'

export function AccountStep({ onDone }: { onDone: () => void }) {
  const create = useCreateAdmin(onDone)
  const fields = create.error instanceof ApiError ? create.error.fields : {}

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    create.mutate({
      setup_token: String(form.get('setup_token')).trim(),
      name: String(form.get('name')),
      email: String(form.get('email')),
      password: String(form.get('password')),
    })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <StepHeading title="Create your admin account">
        This account manages Weir. You can invite more admins later.
      </StepHeading>
      <Field
        placeholder="Paste the token from the server log"
        label="Setup token"
        name="setup_token"
        size="lg"
        hint="Printed in the server log when Weir starts for the first time."
        error={fields.setup_token}
        autoComplete="off"
        spellCheck={false}
        required
      />
      <Field placeholder="you@company.com" label="Name" name="name" size="lg" error={fields.name} autoComplete="name" required />
      <Field
        label="Email"
        name="email"
        type="email"
        size="lg"
        placeholder="you@company.com"
        error={fields.email}
        autoComplete="username"
        required
      />
      <Field
        placeholder="At least 12 characters"
        label="Password"
        name="password"
        type="password"
        size="lg"
        hint="At least 12 characters."
        error={fields.password}
        autoComplete="new-password"
        minLength={12}
        maxLength={128}
        required
      />
      <StepError error={create.error} />
      <StepFooter
        start={
          <Link to={paths.signIn} className="px-1 text-sm">
            I already have an account
          </Link>
        }
      >
        <Button type="submit" variant="primary" size="lg" disabled={create.isPending}>
          Create account and continue
        </Button>
      </StepFooter>
    </form>
  )
}
