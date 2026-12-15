import { useEffect, useRef, useState } from 'react'
import { Navigate } from 'react-router'
import { useSetupStatus, type Schemas } from '../../shared/api'
import { ErrorState, Loading } from '../../shared/components'
import { cn } from '../../shared/cn'
import { paths } from '../../shared/paths'
import { AccountStep } from './AccountStep'
import type { CreatedApplication } from './api'
import { ApplicationStep } from './ApplicationStep'
import { ProviderStep } from './ProviderStep'
import { RequestStep } from './RequestStep'

const steps = ['Create an account', 'Connect a provider', 'Create an application', 'Send a request']

/** The first run wizard. It opens only while Weir has no admin. */
export function SetupPage() {
  const status = useSetupStatus()
  // Stays true after step 1, when Weir no longer needs setup.
  const [open, setOpen] = useState(false)
  if (!open && status.data?.needs_setup && !status.isFetching) setOpen(true)

  if (open) return <Wizard />
  if (status.isFetching || status.data?.needs_setup) return <Loading />
  if (status.isError) return <ErrorState error={status.error} onRetry={() => void status.refetch()} />
  // Without a session the dashboard sends the visitor on to Sign in.
  return <Navigate to={paths.overview} replace />
}

function Wizard() {
  const [step, setStep] = useState(1)
  const [provider, setProvider] = useState<Schemas['Provider'] | null>(null)
  const [application, setApplication] = useState<CreatedApplication | null>(null)
  const content = useRef<HTMLElement>(null)
  const shownStep = useRef(step)

  // The button that was used is gone, so focus would fall back to the page.
  useEffect(() => {
    if (shownStep.current === step) return
    shownStep.current = step
    content.current?.querySelector('h1')?.focus()
  }, [step])

  return (
    <div className="box-border flex min-h-screen flex-col items-center gap-7 px-4 pt-10 pb-16 sm:px-6">
      <title>Set up Weir</title>
      <header className="flex w-full max-w-[760px] flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-2.5">
          <svg width="28" height="28" viewBox="0 0 28 28" fill="none" aria-hidden="true">
            <rect x="1" y="1" width="26" height="26" rx="7" stroke="#0B6E6E" strokeWidth="2" />
            <path d="M6 11c3 0 3 3 6 3s3-3 6-3 3 3 4 3" stroke="#0B6E6E" strokeWidth="2" strokeLinecap="round" />
            <path d="M6 17c3 0 3 3 6 3s3-3 6-3 3 3 4 3" stroke="#0F1B2D" strokeWidth="2" strokeLinecap="round" />
          </svg>
          <span className="text-lg font-semibold">Set up Weir</span>
        </div>
        <span className="text-[13px] text-muted">About 3 minutes</span>
      </header>

      <ol aria-label="Steps" className="m-0 grid w-full max-w-[760px] list-none grid-cols-2 gap-3 p-0 sm:grid-cols-4">
        {steps.map((label, index) => (
          <li key={label} aria-current={index + 1 === step ? 'step' : undefined} className="flex flex-col gap-2">
            <span aria-hidden="true" className={cn('h-1 rounded-sm', index < step ? 'bg-primary' : 'bg-input')} />
            <span className={cn('text-[13px]', index + 1 === step ? 'font-semibold text-ink' : 'text-muted')}>
              {index + 1}. {label}
            </span>
          </li>
        ))}
      </ol>

      <main ref={content} className="box-border w-full max-w-[760px] rounded-2xl border border-line bg-surface p-5 sm:p-8">
        {step === 1 && <AccountStep onDone={() => setStep(2)} />}
        {step === 2 && <ProviderStep connected={provider} onConnected={setProvider} onNext={() => setStep(3)} />}
        {step === 3 && (
          <ApplicationStep
            application={application}
            onSaved={setApplication}
            onBack={() => setStep(2)}
            onNext={() => setStep(4)}
          />
        )}
        {step === 4 && application && <RequestStep application={application} onBack={() => setStep(3)} />}
      </main>
    </div>
  )
}
