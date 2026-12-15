import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api'
import {
  Card,
  CodeBlock,
  DataClassChip,
  DecisionChip,
  Dialog,
  Drawer,
  EmptyState,
  ErrorState,
  Field,
  Loading,
  ModeChip,
  PageHeader,
  SegmentedControl,
  Select,
  StatTile,
  Table,
  Toggle,
} from '.'

describe('layout components', () => {
  it('names a header, a card, a tile and a table', () => {
    render(
      <>
        <PageHeader title="Usage" subtitle="Last 7 days" actions={<button type="button">Export</button>} />
        <Card title="Keys">
          <StatTile label="Requests" value="48,210" hint="Today" />
          <Table label="All keys" minWidth={640}>
            <thead>
              <tr>
                <th scope="col">Name</th>
              </tr>
            </thead>
          </Table>
        </Card>
        <CodeBlock label="First request" code="client = OpenAI()" />
        <EmptyState title="No keys yet" description="Create one to start" />
        <Loading />
      </>,
    )

    expect(screen.getByRole('heading', { level: 1, name: 'Usage' })).toBeTruthy()
    expect(screen.getByRole('region', { name: 'Keys' })).toBeTruthy()
    expect(screen.getByText('48,210')).toBeTruthy()
    expect(screen.getByRole('table', { name: 'All keys' })).toBeTruthy()
    expect(screen.getByRole('region', { name: 'First request' }).textContent).toBe('client = OpenAI()')
    expect(screen.getByRole('heading', { name: 'No keys yet' })).toBeTruthy()
    expect(screen.getByRole('status').textContent).toBe('Loading…')
  })

  it('labels data classes, modes and decisions', () => {
    render(
      <>
        <DataClassChip value="restricted" />
        <ModeChip value="balanced" />
        <DecisionChip value="kept_local" />
      </>,
    )

    expect(screen.getByText('Restricted')).toBeTruthy()
    expect(screen.getByText('Balanced')).toBeTruthy()
    expect(screen.getByText('Kept local')).toBeTruthy()
  })

  it('shows the message of an API error only', async () => {
    const retry = vi.fn()
    const { rerender } = render(<ErrorState error={new ApiError(500, 'internal', 'Try later')} onRetry={retry} />)
    expect(screen.getByRole('alert').textContent).toContain('Try later')
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(retry).toHaveBeenCalledOnce()

    rerender(<ErrorState error={new TypeError('Failed to fetch')} />)
    expect(screen.getByRole('alert').textContent).not.toContain('Failed to fetch')
  })
})

describe('form controls', () => {
  it('ties label, hint and error to the control', () => {
    render(
      <>
        <Field label="Key name" hint="Helps you tell keys apart" error="Required" />
        <Select label="Type" options={[{ value: 'live', label: 'Live' }]} />
      </>,
    )

    const input = screen.getByRole('textbox', { name: 'Key name' })
    expect(input.getAttribute('aria-invalid')).toBe('true')
    const described = input.getAttribute('aria-describedby')!.split(' ')
    expect(described.map((id) => document.getElementById(id)?.textContent)).toEqual([
      'Helps you tell keys apart',
      'Required',
    ])
    expect(screen.getByRole('combobox', { name: 'Type' }).textContent).toBe('Live')
  })

  it('switches a toggle and a segmented control', async () => {
    const toggle = vi.fn()
    const pick = vi.fn()
    render(
      <>
        <Toggle label="Name detection" checked={false} onChange={toggle} />
        <SegmentedControl
          label="Privacy mode"
          value="monitor"
          onChange={pick}
          options={[
            { value: 'monitor', label: 'Monitor' },
            { value: 'strict', label: 'Strict' },
          ]}
        />
      </>,
    )

    await userEvent.click(screen.getByRole('switch', { name: 'Name detection' }))
    expect(toggle).toHaveBeenCalledWith(true)
    expect(screen.getByRole('button', { name: 'Monitor' }).getAttribute('aria-pressed')).toBe('true')
    await userEvent.click(screen.getByRole('button', { name: 'Strict' }))
    expect(pick).toHaveBeenCalledWith('strict')
  })
})

describe.each([
  ['Dialog', Dialog],
  ['Drawer', Drawer],
])('%s', (_, Component) => {
  it('is named by its title and asks to close', async () => {
    const close = vi.fn()
    render(
      <Component title="Create API key" subtitle="For Support Copilot" onClose={close}>
        <p>Body</p>
      </Component>,
    )

    const dialog = screen.getByRole('dialog', { name: 'Create API key' })
    await userEvent.click(screen.getByRole('button', { name: 'Close' }))
    // What the browser sends for the Escape key.
    fireEvent(dialog, new Event('cancel', { cancelable: true }))
    expect(close).toHaveBeenCalledTimes(2)
  })
})
