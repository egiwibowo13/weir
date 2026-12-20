/** Turns a name into an ID the server accepts: lowercase, dashes for anything else. */
export function idOf(name: string): string {
  const id = name
    .toLowerCase()
    .replace(/[^a-z0-9_.:-]+/g, '-')
    .replace(/^[^a-z0-9]+/, '')
    .slice(0, 90)
  return id || 'model'
}

