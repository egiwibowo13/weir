/** The chain is verified from here in T44. Until then nothing is claimed. */
export function IntegrityBanner() {
  return (
    <div role="status" className="flex items-center gap-2.5 rounded-xl border border-line bg-surface px-4 py-3.5">
      <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
        <path d="M10 2l6 2.5v5c0 4-2.7 6.8-6 8.5-3.3-1.7-6-4.5-6-8.5v-5L10 2z" stroke="#5B6576" strokeWidth="1.6" strokeLinejoin="round" />
      </svg>
      <span className="text-sm text-secondary">
        <strong className="font-semibold">Log integrity.</strong> Not checked yet.
      </span>
    </div>
  )
}
