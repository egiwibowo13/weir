import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Navigate } from 'react-router'
import {
  ApiError,
  setupProgressQueryKey,
  useSession,
  useSetupProgress,
  useSetupStatus,
  type Schemas,
} from '../../shared/api'
import { ErrorState, Loading } from '../../shared/components'
import { cn } from '../../shared/cn'
import { paths } from '../../shared/paths'
import { AccountStep } from './AccountStep'
import type { CreatedApplication } from './api'
import { ApplicationStep } from './ApplicationStep'
import { ProviderStep } from './ProviderStep'
import { RequestStep } from './RequestStep'

const steps = ['Create an account', 'Connect a provider', 'Create an application', 'Send a request']

interface Start {
  step: number
  provider: Schemas['Provider'] | null
}

/**
 * The first run wizard. It opens while Weir has no admin, and again for a signed
 * in admin whose setup is not finished, at the first step that is still open.
 */
export function SetupPage() {
  const status = useSetupStatus()
  const needsSetup = status.data?.needs_setup === true
  const signedInCheck = status.isSuccess && !needsSetup
  const session = useSession({ enabled: signedInCheck })
  const progress = useSetupProgress(signedInCheck && Boolean(session.data))
  // Kept after step 1, when Weir no longer needs setup.
  const [start, setStart] = useState<Start | null>(null)
  if (!start && !status.isFetching) {
    if (needsSetup) {
      setStart({ step: 1, provider: null })
    } else if (session.data && progress.data && !progress.isFetching && !progress.data.complete) {
      const { hasProvider, hasRoute, provider } = progress.data
      setStart({ step: hasProvider && hasRoute ? 3 : 2, provider })
    }
  }

  if (start) return <Wizard start={start} />
  if (status.isFetching || needsSetup) return <Loading />
  if (status.isError) return <ErrorState error={status.error} onRetry={() => void status.refetch()} />
  if (session.error instanceof ApiError && session.error.status === 401) return <Navigate to={paths.signIn} replace />
  if (session.isError) return <ErrorState error={session.error} onRetry={() => void session.refetch()} />
  if (!session.data) return <Loading />
  if (progress.isError) return <ErrorState error={progress.error} onRetry={() => void progress.refetch()} />
  if (!progress.data || progress.isFetching) return <Loading />
  return <Navigate to={paths.overview} replace />
}

function Wizard({ start }: { start: Start }) {
  const queryClient = useQueryClient()
  const [step, setStep] = useState(start.step)
  const [provider, setProviderState] = useState<Schemas['Provider'] | null>(start.provider)
  const [application, setApplicationState] = useState<CreatedApplication | null>(null)
  // The dashboard banner reads this, so it must not show old answers.
  const refreshProgress = () => void queryClient.invalidateQueries({ queryKey: setupProgressQueryKey })
  const setProvider = (next: Schemas['Provider']) => {
    setProviderState(next)
    refreshProgress()
  }
  const setApplication = (next: CreatedApplication) => {
    setApplicationState(next)
    refreshProgress()
  }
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
