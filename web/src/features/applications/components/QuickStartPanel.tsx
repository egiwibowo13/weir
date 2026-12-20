import { useState } from 'react'
import { Button, CodeBlock, Panel } from '../../../shared/components'
import { gatewayUrl } from '../../../shared/gateway'
import type { ApplicationSetup } from '../api'
import { Hint } from './Facts'

function sample() {
  return `from openai import OpenAI

client = OpenAI(
    base_url=${JSON.stringify(gatewayUrl())},
    api_key="YOUR_WEIR_KEY"
)

reply = client.chat.completions.create(
    model="auto",
    messages=[{"role": "user", "content": "Hello"}]
)`
}

export function QuickStartPanel({ setup }: { setup: ApplicationSetup }) {
  const route = setup.route
  const [copied, setCopied] = useState(false)
  return (
    <Panel
      title="Quick start"
      action={
        route && (
          <Button
            size="sm"
            onClick={() => {
              void navigator.clipboard?.writeText(sample())
              setCopied(true)
              setTimeout(() => setCopied(false), 2000)
            }}
          >
            {copied ? 'Copied' : 'Copy'}
          </Button>
        )
      }
    >
      {route ? (
        <>
          <CodeBlock label="Sample request" code={sample()} />
          <Hint>
            Use model auto for the default model. Or use the model name of any model on the Model tab.
          </Hint>
        </>
      ) : (
        <p className="m-0 text-[13px] text-muted">A sample request shows here once the application has a model.</p>
      )}
    </Panel>
  )
}
