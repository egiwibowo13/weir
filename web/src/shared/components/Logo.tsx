/** The Weir mark, for dark backgrounds. */
export function Logo({ size = 28 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 28 28" fill="none" aria-hidden="true">
      <rect x="1" y="1" width="26" height="26" rx="7" stroke="#5FC4C0" strokeWidth="2" />
      <path d="M6 11c3 0 3 3 6 3s3-3 6-3 3 3 4 3" stroke="#5FC4C0" strokeWidth="2" strokeLinecap="round" />
      <path d="M6 17c3 0 3 3 6 3s3-3 6-3 3 3 4 3" stroke="#C9D2DF" strokeWidth="2" strokeLinecap="round" />
    </svg>
  )
}
