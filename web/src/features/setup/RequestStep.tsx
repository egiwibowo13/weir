import { Link } from 'react-router'
import { Button, buttonClass, CodeBlock, Loading } from '../../shared/components'
import { cn } from '../../shared/cn'
import { paths } from '../../shared/paths'
import { useFirstRequest, useSampleModel, type CreatedApplication } from './api'
import { receivedText } from './requestStatus'
import { StepFooter, StepHeading } from './Step'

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

export function RequestStep({ application, onBack }: { application: CreatedApplication; onBack: () => void }) {
  const model = useSampleModel()
  const request = useFirstRequest(application.id)
  const event = request.data
  // A refetch clears isError until it fails again. The times stay put.
  const failing = request.errorUpdatedAt > request.dataUpdatedAt

  return (
    <div className="flex flex-col gap-[18px]">
      <StepHeading title="Send your first request">
        Point any OpenAI SDK at Weir. Only the base URL and key change.
      </StepHeading>
      {model.isPending ? (
        <Loading />
      ) : (
        <CodeBlock label="Sample request" code={sample(application.key ?? '', model.data ?? 'chat_default')} />
      )}
      <p className="m-0 text-xs text-muted">This key is shown only once. Copy it before you leave this page.</p>
      {model.data === null && (
        <p className="m-0 text-[13px] text-warning">
          No model is set up yet. Add one in{' '}
          {/* A new tab, so that this page and its key stay. */}
          <Link to={paths.providers} target="_blank" rel="noopener">
            Providers and Models
          </Link>{' '}
          before you send the request.
        </p>
      )}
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
      <StepFooter
        start={
          <Button size="lg" onClick={onBack}>
            Back
          </Button>
        }
      >
        <Link to={paths.overview} className={buttonClass('primary', 'lg')}>
          Go to dashboard
        </Link>
      </StepFooter>
    </div>
  )
}
