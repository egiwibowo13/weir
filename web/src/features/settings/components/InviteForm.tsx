import { useState, type FormEvent } from 'react'
import { errorMessage } from '../../../shared/api'
import { Button, Card, Dialog, Field } from '../../../shared/components'
import { useInviteAdmin, type Invite } from '../api'

const emailPattern = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function InviteForm() {
  const invite = useInviteAdmin()
  const [email, setEmail] = useState('')
  const [error, setError] = useState<string>()
  const [created, setCreated] = useState<Invite>()

  function submit(event: FormEvent) {
    event.preventDefault()
    const value = email.trim()
    if (!emailPattern.test(value)) {
      setError('Enter a valid email address')
      return
    }
    setError(undefined)
    invite.mutate(value, {
      onSuccess(result) {
        setEmail('')
        setCreated(result)
      },
    })
  }

  return (
    <Card title="Invite an admin" padding="lg">
      <span className="-mt-2.5 text-[13px] text-muted">In this version every admin has full access. Roles come later.</span>
      <form noValidate onSubmit={submit} className="flex flex-wrap items-end gap-3">
        <Field
          label="Work email"
          type="email"
          placeholder="name@company.com"
          className="flex-[1_1_260px]"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          error={error ?? (invite.isError ? errorMessage(invite.error) : undefined)}
        />
        <Button type="submit" variant="primary" disabled={invite.isPending}>
          {invite.isPending ? 'Sending…' : 'Send invite'}
        </Button>
      </form>
      <span className="text-xs text-muted">No email server set up? Weir gives you an invite link to share instead.</span>

      {created && (
        <Dialog
          title="Invite created"
          subtitle={created.email}
          onClose={() => {
            setCreated(undefined)
            invite.reset()
          }}
        >
          <Field
            placeholder="The link appears here"
            label="Invite link"
            readOnly
            value={created.invite_url}
            onFocus={(event) => event.currentTarget.select()}
            hint={`Share it with ${created.email}. It works once, and is shown only now. It expires on ${new Date(created.expires_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}.`}
          />
          <div className="flex justify-end">
            <Button
              variant="primary"
              onClick={() => {
                setCreated(undefined)
                invite.reset()
              }}
            >
              Done
            </Button>
          </div>
        </Dialog>
      )}
    </Card>
  )
}
