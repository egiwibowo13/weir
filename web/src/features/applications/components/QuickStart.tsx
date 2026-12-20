import { Card, CodeBlock } from '../../../shared/components'
import type { ApplicationSetup } from '../api'
import { gatewayUrl } from '../../../shared/gateway'
import { Hint } from './Facts'

function sample(model: string) {
  return `from openai import OpenAI

client = OpenAI(
    base_url=${JSON.stringify(gatewayUrl())},
    api_key="YOUR_WEIR_KEY"
)

reply = client.chat.completions.create(
    model=${JSON.stringify(model)},
    messages=[{"role": "user", "content": "Hello"}]
)`
}

export function QuickStart({ setup }: { setup: ApplicationSetup }) {
  const route = setup.route
  return (
    <Card title="Quick start">
      {route ? (
        <>
          <CodeBlock label="Sample request" code={sample(route.name)} />
          <Hint>
            Use the route name {route.name} as the model. If the name you wanted was taken, Weir adds a number to the
            end of it, so always copy the name shown here. Replace YOUR_WEIR_KEY with a key from this page.
          </Hint>
        </>
      ) : (
        <p className="m-0 text-[13px] text-muted">A sample request shows here once the application has a route.</p>
      )}
    </Card>
  )
}
