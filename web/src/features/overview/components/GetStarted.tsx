import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { cn } from '../../../shared/cn'
import { Card, CodeBlock, ErrorState, Loading, PageHeader, StatTile } from '../../../shared/components'
import { paths } from '../../../shared/paths'
import { useFirstApplication, type Overview } from '../api'
import { providerName } from '../format'

/** The data plane listens on its own port, next to the dashboard. */
const sample = () => `from openai import OpenAI

client = OpenAI(
    base_url="${window.location.protocol}//${window.location.hostname}:8080/v1",
    api_key="YOUR_WEIR_KEY"
)

client.chat.completions.create(
    model="chat_default",
    messages=[{"role": "user", "content": "Hello"}]
)`

const modeNames = { monitor: 'Monitor', balanced: 'Balanced', strict: 'Strict' }

interface StepProps {
  title: string
  done?: boolean
  children: ReactNode
}

function Step({ title, done, children }: StepProps) {
  return (
    <li
      className={cn(
        'flex items-start gap-3.5 rounded-xl border p-4',
        done ? 'border-primary-line bg-primary-tint' : 'border-line bg-surface',
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          'inline-flex size-6 flex-none items-center justify-center rounded-full border-2',
          done ? 'border-primary bg-primary' : 'border-nav-text bg-surface',
        )}
      >
        {done && (
          <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
            <path
              d="M2.5 6.2l2.3 2.3L9.5 3.8"
              stroke="#FFFFFF"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        )}
      </span>
      <div className="flex flex-col gap-1">
        <h3 className="m-0 text-sm font-semibold">
          {title}
          {done && <span className="sr-only">, done</span>}
        </h3>
        {children}
      </div>
    </li>
  )
}

const text = 'm-0 text-[13px] leading-normal text-muted'
const action = 'self-start text-[13px] font-medium'

export function GetStarted({ providers }: { providers: Overview['providers'] }) {
  const application = useFirstApplication(true)
  const app = application.data
  const connected = providers[0]
  const done = Number(Boolean(connected)) + Number(Boolean(app))
  const appPage = app ? `${paths.applications}/${app.id}` : paths.applications

  return (
    <>
      <PageHeader title="Welcome to Weir" subtitle="Your dashboard fills in once requests start flowing through Weir" />
      <div className="flex flex-wrap items-start gap-4">
        <Card
          title="Get started"
          padding="lg"
          className="flex-[1_1_380px]"
          actions={application.data !== undefined && <span className="text-[13px] text-muted">{done} of 4 done</span>}
        >
          {application.isPending ? (
            <Loading />
          ) : application.data === undefined ? (
            <ErrorState error={application.error} onRetry={() => void application.refetch()} />
          ) : (
            <ol className="m-0 flex list-none flex-col gap-3.5 p-0">
              <Step title="Connect a provider" done={Boolean(connected)}>
                {connected ? (
                  <p className={text}>{providerName(connected.slug)} is connected</p>
                ) : (
                  <>
                    <p className={text}>Add the AI provider your apps will use</p>
                    <Link to={paths.providers} className={action}>
                      Open Providers
                    </Link>
                  </>
                )}
              </Step>
              <Step title="Create an application" done={Boolean(app)}>
                {app ? (
                  <p className={text}>
                    {app.name}, {modeNames[app.mode]} mode
                  </p>
                ) : (
                  <>
                    <p className={text}>Each app gets its own keys, privacy mode and limits</p>
                    <Link to={paths.applications} className={action}>
                      New application
                    </Link>
                  </>
                )}
              </Step>
              <Step title="Send your first request">
                <p className={text}>Point your OpenAI SDK at Weir with your new key</p>
                <Link to={appPage} className={action}>
                  Get a key
                </Link>
              </Step>
              <Step title="Review what Weir found">
                <p className={text}>After a few days in Monitor mode, switch to Balanced</p>
                <Link to={paths.applications} className={action}>
                  Open Applications
                </Link>
              </Step>
            </ol>
          )}
        </Card>
        <Card title="Your first request" padding="lg" className="flex-[1_1_380px]">
          <CodeBlock label="Sample request" code={sample()} />
          <div role="status" className="flex items-center gap-2.5 rounded-[10px] bg-segment px-3.5 py-3 text-[13px] text-secondary">
            <span aria-hidden="true" className="size-2 flex-none rounded-full bg-nav-label" />
            Waiting for the first request…
          </div>
        </Card>
      </div>
      <section aria-label="Empty numbers" className="grid grid-cols-[repeat(auto-fit,minmax(180px,1fr))] gap-4">
        {['Requests', 'Protected', 'Kept local', 'Blocked'].map((label) => (
          <StatTile key={label} label={label} value="0" tone="empty" />
        ))}
      </section>
    </>
  )
}
