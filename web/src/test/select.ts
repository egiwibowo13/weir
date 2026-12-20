import { screen, within } from '@testing-library/react'

/** Opens a shadcn select by its trigger and picks the option with this name. */
export async function choose(user: { click: (element: Element) => Promise<unknown> }, trigger: HTMLElement, option: string) {
  await user.click(trigger)
  const list = await screen.findByRole('listbox')
  await user.click(within(list).getByRole('option', { name: option }))
}
