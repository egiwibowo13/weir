export function Loading({ label = 'Loading…' }: { label?: string }) {
  return (
    <div role="status" className="flex justify-center px-6 py-10 text-sm text-muted">
      {label}
    </div>
  )
}
