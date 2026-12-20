import { useState } from 'react'
import { Link } from 'react-router'
import { Button, Chip, Dialog, EmptyState, ErrorState, Loading, PageHeader, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '../../../shared/components'
import { errorMessage } from '../../../shared/api'
import { paths } from '../../../shared/paths'
import { cn } from '../../../shared/cn'
import { useRollback, useVersion, useVersions, type PolicyVersion } from '../api'
import { diffLines } from '../diff'

const when = (iso: string | null) =>
  iso
    ? new Date(iso).toLocaleString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })
    : ''

const diffTone = {
  added: 'text-[#7EE2C4]',
  removed: 'text-[#F3B6AE]',
  same: '',
} as const

const marker = { added: '+ ', removed: '− ', same: '  ' } as const

export function VersionsPage() {
  const versions = useVersions()
  const rollback = useRollback()
  const [shown, setShown] = useState<number | null>(null)
  const [target, setTarget] = useState<PolicyVersion>()
  const [notice, setNotice] = useState<string>()

  const published = (versions.data ?? []).filter((item) => item.status !== 'draft')
  const current = shown ?? published[0]?.version ?? null
  const position = published.findIndex((item) => item.version === current)
  const before = position >= 0 ? (published[position + 1]?.version ?? null) : null
  const after = useVersion(current)
  const previous = useVersion(before)
  const fromFile = (item: PolicyVersion) => item.status !== 'draft' && item.published_by === null

  function confirm() {
    if (!target) return
    rollback.mutate(target.version, {
      onSuccess: (created) => {
        setNotice(`Version ${created.version} is now active for all applications.`)
        setShown(null)
        setTarget(undefined)
      },
    })
  }

  return (
    <>
      <div>
        <Link to={paths.policies} className="text-[13px] font-medium">
          Back to Policies
        </Link>
      </div>
      <PageHeader title="Version history" subtitle="Policy set default. Every event in Activity records the version that decided it." />
      {notice && (
        <div role="status" className="flex items-center gap-2.5 rounded-xl border border-primary-line bg-primary-soft px-4 py-3.5 text-sm text-primary-hover">
          <span aria-hidden="true" className="size-2 rounded-full bg-primary" />
          {notice}
        </div>
      )}
      {versions.isPending ? (
        <Loading />
      ) : !versions.data ? (
        <div className="rounded-xl border border-line bg-surface">
          <ErrorState error={versions.error} onRetry={() => void versions.refetch()} />
        </div>
      ) : published.length === 0 ? (
        <div className="rounded-xl border border-line bg-surface">
          <EmptyState title="No published versions" description="Publish a draft on the Policies page to start a history." />
        </div>
      ) : (
        <>
          <section className="rounded-xl border border-line bg-surface">
            <Table label="Versions" minWidth={900}>
              <TableHeader>
                <TableRow>
                  <TableHead>Version</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Published by</TableHead>
                  <TableHead>When</TableHead>
                  <TableHead>Note</TableHead>
                  <TableHead>Action</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {published.map((item) => {
                  const active = item.status === 'active'
                  return (
                    <TableRow key={item.version} selected={item.version === current} onActivate={() => setShown(item.version)} className={cn(active && 'bg-primary-tint')}>
                      <TableHead scope="row" className="text-left font-semibold">
                        <button
                          type="button"
                          aria-pressed={item.version === current}
                          onClick={() => setShown(item.version)}
                          className="cursor-pointer border-0 bg-transparent p-0 font-semibold text-ink underline-offset-2 hover:underline"
                        >
                          Version {item.version}
                        </button>
                      </TableHead>
                      <TableCell>{active ? <Chip tone="teal">Active</Chip> : <span className="text-xs text-muted">Replaced</span>}</TableCell>
                      <TableCell>{fromFile(item) ? 'weir.yaml' : 'Admin'}</TableCell>
                      <TableCell>{when(item.published_at)}</TableCell>
                      <TableCell>{item.note}</TableCell>
                      <TableCell>
                        {active ? (
                          <span className="text-xs text-muted">Current</span>
                        ) : (
                          <Button size="sm" onClick={() => setTarget(item)}>
                            Roll back
                          </Button>
                        )}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </section>
          <section aria-labelledby="diff" className="flex flex-col gap-3 rounded-xl border border-line bg-surface p-5">
            <h2 id="diff" className="m-0 text-base font-semibold">
              {current ? `Changes in version ${current}` : 'Changes'}
            </h2>
            {after.isError || previous.isError ? (
              <p role="alert" className="m-0 text-[13px] text-danger">
                The versions could not be loaded.
              </p>
            ) : !after.data || (before !== null && !previous.data) ? (
              <Loading />
            ) : (
              <pre
                aria-label="Changes"
                className="m-0 overflow-x-auto rounded-[10px] bg-ink p-4 font-mono text-[13px] leading-[1.7] text-code-text"
              >
                {diffLines(previous.data?.source_yaml ?? '', after.data.source_yaml).map((line, index) => (
                  <span key={index} data-kind={line.kind} className={cn('block', diffTone[line.kind])}>
                    {marker[line.kind]}
                    {line.text}
                  </span>
                ))}
              </pre>
            )}
          </section>
        </>
      )}

      {target && (
        <Dialog
          title={`Roll back to version ${target.version}`}
          onClose={() => {
            setTarget(undefined)
            rollback.reset()
          }}
        >
          <div className="flex flex-col gap-[18px]">
            <p className="m-0 text-sm text-secondary">
              This publishes the policies of version {target.version} as a new version. Version history is kept, and your draft is not changed.
            </p>
            {rollback.isError && (
              <p role="alert" className="m-0 text-[13px] text-danger">
                {errorMessage(rollback.error)}
              </p>
            )}
            <div className="flex justify-end gap-2.5">
              <Button
                onClick={() => {
                  setTarget(undefined)
                  rollback.reset()
                }}
              >
                Cancel
              </Button>
              <Button variant="primary" onClick={confirm} disabled={rollback.isPending}>
                Roll back
              </Button>
            </div>
          </div>
        </Dialog>
      )}
    </>
  )
}
