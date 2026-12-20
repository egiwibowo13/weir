import { Link } from 'react-router'
import { buttonClass, CodeBlock } from '../../shared/components'
import { cn } from '../../shared/cn'
import { paths } from '../../shared/paths'
import { useFirstRequest, type Connection } from './api'
import { receivedText } from './requestStatus'
import { StepFooter, StepHeading } from './Step'

/** What the server did with the provider, in plain words. */
function providerNotice(connection: Connection, typedKey: boolean) {
  const name = connection.provider.slug
  if (!connection.provider_reused) return null
  return `Weir used your existing provider ${name}. Its saved credentials were kept${typedKey ? ' and the key you typed was not used' : ''}.`
}

/** The data plane listens on its own port, next to the dashboard. */
const gatewayUrl = () => `${window.location.protocol}//${window.location.hostname}:8080/v1`

function sample(key: string, model: string) {
  return `from openai import OpenAI

client = OpenAI(
    base_url=${JSON.stringify(gatewayUrl())},
    api_key=${JSON.stringify(key)}
)

reply = client.chat.completions.create(
    model=${JSON.stringify(model)},
    messages=[{"role": "user",
               "content": "My email is rina@contoh.co.id, say hi"}]
)`
}

export function RequestStep({ connection, typedKey }: { connection: Connection; typedKey: boolean }) {
  const application = connection.application
  const request = useFirstRequest(application.id)
  const event = request.data
  // A refetch clears isError until it fails again. The times stay put.
  const failing = request.errorUpdatedAt > request.dataUpdatedAt
  const notice = providerNotice(connection, typedKey)

  return (
    <div className="flex flex-col gap-[18px]">
      <StepHeading title="Send your first request">
        Point any OpenAI SDK at Weir. Only the base URL and key change.
      </StepHeading>
      {notice && (
        <p role="status" className="m-0 rounded-[10px] bg-segment px-4 py-3 text-[13px] text-secondary">
          {notice}
        </p>
      )}
      <CodeBlock label="Sample request" code={sample(connection.key.key, connection.route.name)} />
      <p className="m-0 text-xs text-muted">This key is shown only once. Copy it before you leave this page.</p>
      <div
        role="status"
        className={cn(
          'flex items-center gap-2.5 rounded-[10px] px-4 py-3.5 text-sm',
          event ? 'bg-primary-soft text-primary-hover' : 'bg-segment text-secondary',
        )}
      >
        <span aria-hidden="true" className={cn('size-2.5 shrink-0 rounded-full', event ? 'bg-primary' : 'bg-nav-label')} />
        <span>
          {event
            ? receivedText(event, application.mode)
            : failing
              ? 'Weir cannot check for your request right now. It keeps trying.'
              : 'Waiting for your first request…'}
        </span>
      </div>
      <StepFooter>
        <Link to={paths.overview} className={buttonClass('primary', 'lg')}>
          Go to dashboard
        </Link>
      </StepFooter>
    </div>
  )
}
