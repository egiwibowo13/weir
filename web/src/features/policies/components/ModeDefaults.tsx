const rows = [
  { mode: 'Monitor', confidential: 'Logged only', restricted: 'Logged only' },
  { mode: 'Balanced', confidential: 'Masked, reversible', restricted: 'Kept on a local model' },
  { mode: 'Strict', confidential: 'Masked if the provider keeps no data, else kept local', restricted: 'Kept on a local model' },
]

const cell = 'border-t border-line-soft px-3 py-2.5 align-top text-[13px]'

/** What Weir does when no rule matches. Each application picks its own mode. */
export function ModeDefaults({ open }: { open: boolean }) {
  return (
    <details open={open} className="rounded-xl border border-line bg-surface px-5 py-4">
      <summary className="cursor-pointer text-sm font-semibold">What happens without policies</summary>
      <div className="mt-3 flex flex-col gap-3">
        <p className="m-0 text-[13px] text-muted">
          Every application has a mode, and the mode already protects data. Policies are for exceptions. A policy about specific
          detections, such as Phone, changes only those values, and the rest of the request still follows the mode. A policy that
          blocks a request or keeps it local applies to the whole request.
        </p>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[560px] border-collapse text-left">
            <caption className="sr-only">What each mode does with a request, by data class</caption>
            <thead>
              <tr>
                <th scope="col" className="px-3 py-2 text-xs font-semibold uppercase tracking-[0.8px] text-muted">Mode</th>
                <th scope="col" className="px-3 py-2 text-xs font-semibold uppercase tracking-[0.8px] text-muted">Public or Internal</th>
                <th scope="col" className="px-3 py-2 text-xs font-semibold uppercase tracking-[0.8px] text-muted">Confidential</th>
                <th scope="col" className="px-3 py-2 text-xs font-semibold uppercase tracking-[0.8px] text-muted">Restricted</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.mode}>
                  <th scope="row" className={`${cell} font-semibold`}>{row.mode}</th>
                  <td className={cell}>Allowed</td>
                  <td className={cell}>{row.confidential}</td>
                  <td className={cell}>{row.restricted}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-xs text-muted">
          <li>If no local model can take the data, the request is blocked.</li>
          <li>The allowed data of each model always applies, with or without policies.</li>
          <li>In responses, data above Internal is masked, except in Monitor.</li>
          <li>When the privacy check fails, Strict blocks the request. The other modes let it through.</li>
        </ul>
      </div>
    </details>
  )
}
