import { Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Button, ConfirmDialog, Dialog, EmptyState, SegmentedControl } from '../../../shared/components'
import { cn } from '../../../shared/cn'
import { paths } from '../../../shared/paths'
import { errorMessage } from '../../../shared/api'
import { useApplications, useDetectors, useSaveDraft, useValidation, type PolicyProblem, type PolicySet } from '../api'
import { actionBadge, addRule, applicationSlug, emptyPolicyText, parseRules, removeRule, ruleSummary } from '../rules'
import { useDebounced } from '../useDebounced'
import { AddRuleDialog } from './AddRuleDialog'
import { EditPolicyDialog } from './EditPolicyDialog'
import { ModeDefaults } from './ModeDefaults'
import { PublishDialog } from './PublishDialog'
import { Simulator } from './Simulator'
import { YamlEditor } from './YamlEditor'

const views = [
  { value: 'list', label: 'List' },
  { value: 'yaml', label: 'YAML' },
] as const

const card = 'rounded-xl border border-line bg-surface'

/** The draft is saved this long after the last change. */
const autosaveDelay = 800

const noop = () => {}

export function Workspace({ set }: { set: PolicySet }) {
  const activeText = set.active?.source_yaml ?? null
  const initial = set.draft?.source_yaml ?? activeText ?? emptyPolicyText
  const fileManaged = set.managed_by_file
  const save = useSaveDraft()
  const detectors = useDetectors()
  const applications = useApplications()
  const [text, setText] = useState(initial)
  const [saved, setSaved] = useState(initial)
  const [source, setSource] = useState<'draft' | 'live'>('draft')
  const [view, setView] = useState<'list' | 'yaml'>('list')
  const [editing, setEditing] = useState<number | null>(null)
  const [removing, setRemoving] = useState<number | null>(null)
  const [testing, setTesting] = useState(false)
  const [adding, setAdding] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [notice, setNotice] = useState<string>()

  // The live version is only looked at. Changes always go to the draft.
  const showingLive = source === 'live' && !fileManaged
  const shown = showingLive ? (activeText ?? emptyPolicyText) : text
  const readOnly = fileManaged || showingLive

  const parsed = useMemo(() => parseRules(shown), [shown])
  const draftParsed = useMemo(() => parseRules(text), [text])
  const settled = useDebounced(text)
  const validation = useValidation(!draftParsed.error && settled === text ? text : null)
  const checked = !draftParsed.error && settled === text && validation.data !== undefined
  const problems: PolicyProblem[] = draftParsed.error
    ? [draftParsed.error]
    : settled === text && validation.data && !validation.data.valid
      ? validation.data.errors
      : []

  const dirty = text !== saved
  const differsFromLive = activeText === null ? Boolean(set.draft) || dirty : text !== activeText
  const appName = (slug: string) => applications.data?.find((item) => applicationSlug(item.name) === slug)?.name ?? slug
  const nameOf = (id: string) => detectors.data?.find((detector) => detector.detector_id === id)?.name ?? id
  const editedRule = editing === null ? undefined : parsed.rules[editing]
  const removedRule = removing === null ? undefined : parsed.rules[removing]

  // Every change is kept as the draft, shortly after the last one.
  const { mutate: saveDraft, isPending: saving } = save
  const savable = !fileManaged && dirty && !saving && !save.isError && checked && problems.length === 0
  useEffect(() => {
    if (!savable) return
    const submitted = text
    const timer = setTimeout(
      () => saveDraft(submitted, { onSuccess: () => setSaved(submitted) }),
      autosaveDelay,
    )
    return () => clearTimeout(timer)
  }, [savable, text, saveDraft])

  function edit(next: string) {
    setNotice(undefined)
    if (save.isError) save.reset()
    setText(next)
  }

  const status = save.isError
    ? { text: `Your changes are not saved. ${errorMessage(save.error)}`, tone: 'text-danger', alert: true }
    : problems.length > 0
      ? { text: 'Fix the problems below. Changes are saved once they are valid.', tone: 'text-warning', alert: false }
      : dirty || saving
        ? { text: 'Saving your changes', tone: 'text-muted', alert: false }
        : notice
          ? { text: notice, tone: 'text-primary', alert: false }
          : differsFromLive
            ? { text: 'Changes saved as a draft. They are not live yet.', tone: 'text-muted', alert: false }
            : { text: 'No changes. The draft matches the live version.', tone: 'text-muted', alert: false }

  const canPublish = !fileManaged && !dirty && !saving && problems.length === 0 && Boolean(set.draft) && differsFromLive

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col gap-0.5">
          <span className="text-[13px] text-muted">
            {set.active ? (
              <>
                Live now: <strong className="font-semibold text-ink">version {set.active.version}</strong>
              </>
            ) : (
              'Nothing is published yet'
            )}
          </span>
          {!fileManaged && (
            <span role={status.alert ? 'alert' : 'status'} className={cn('text-[13px]', status.tone)}>
              {status.text}
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <Link to={`${paths.policies}/versions`} className="text-[13px] font-medium">
            Version history
          </Link>
          <Button onClick={() => setTesting(true)}>Test policies</Button>
          {!fileManaged && (
            <Button variant="primary" onClick={() => setPublishing(true)} disabled={!canPublish}>
              Publish
            </Button>
          )}
        </div>
      </div>

      {fileManaged && (
        <div className="flex flex-col gap-1 rounded-[10px] bg-primary-soft px-3.5 py-3 text-[13px] text-secondary">
          <strong className="font-semibold text-ink">Set in weir.yaml</strong>
          <span>
            These policies are loaded from a file, so the dashboard cannot change them. Edit the file and restart Weir. To manage policies
            here instead, remove policies.files from weir.yaml.
          </span>
        </div>
      )}

      <ModeDefaults open={parsed.rules.length === 0} />

      <section aria-labelledby="rule-list" className={cn(card, 'flex min-w-0 flex-col gap-3 p-5')}>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 id="rule-list" className="m-0 text-base font-semibold">
            Your policies
          </h2>
          <div className="flex flex-wrap items-center gap-2.5">
            {!fileManaged && (
              <SegmentedControl
                label="Version to show"
                options={[
                  { value: 'draft', label: 'Draft' },
                  { value: 'live', label: set.active ? `Live, version ${set.active.version}` : 'Live' },
                ]}
                value={showingLive ? 'live' : 'draft'}
                onChange={setSource}
                size="sm"
              />
            )}
            <SegmentedControl label="Editor view" options={views} value={view} onChange={setView} size="sm" />
            <Button
              variant="primary"
              onClick={() => setAdding(true)}
              disabled={readOnly || Boolean(draftParsed.error)}
              title={fileManaged ? 'These policies are set in weir.yaml' : showingLive ? 'Switch to Draft to add a policy' : undefined}
            >
              Add policy
            </Button>
          </div>
        </div>
        {showingLive ? (
          <p className="m-0 rounded-lg bg-local-soft px-3 py-2 text-[13px] text-local">
            {set.active
              ? `This is what is live now, version ${set.active.version}. You can look but not change it. Switch to Draft to make changes.`
              : 'Nothing is live yet, so applications use their mode only. Publish your draft to turn policies on.'}
          </p>
        ) : (
          <p className="m-0 text-xs text-muted">
            A policy says what to do with a request that matches, for the applications you pick. If several policies match, the
            strongest action wins: block, keep local, mask reversible, mask permanent, then allow. The order of this list does not
            matter. A policy that lists detections, such as Phone, changes only those values, and the rest of the request follows the
            mode.
          </p>
        )}

        {view === 'yaml' ? (
          <YamlEditor value={shown} onChange={readOnly ? noop : edit} readOnly={readOnly} label="Policy YAML" />
        ) : parsed.error ? (
          <p role="alert" className="m-0 text-sm text-danger">
            The YAML has an error, so the list is not available. Fix it in the YAML view.
          </p>
        ) : parsed.rules.length === 0 && showingLive ? (
          <EmptyState title="No live policies" description="Applications follow their privacy mode without any policy." />
        ) : parsed.rules.length === 0 ? (
          <EmptyState
            title="No policies yet"
            description="Add a policy for an exception to the mode, such as blocking credentials or keeping health data local."
            action={
              !readOnly && (
                <Button variant="primary" onClick={() => setAdding(true)}>
                  Add policy
                </Button>
              )
            }
          />
        ) : (
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {parsed.rules.map((item, position) => {
              const badge = actionBadge[item.action]
              return (
                <li key={`${item.name}-${position}`} className="flex items-stretch gap-2">
                  <button
                    type="button"
                    onClick={() => setEditing(position)}
                    className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-6 gap-y-1 rounded-lg border border-line bg-surface px-4 py-3 text-left hover:border-primary-line hover:bg-primary-tint"
                  >
                    <span className="flex min-w-0 flex-col gap-1">
                      <span className="font-mono text-[13px] font-semibold">{item.name || 'Unnamed policy'}</span>
                      <span className="text-xs text-secondary">{ruleSummary(item, nameOf)}</span>
                      <span className="text-xs text-secondary">
                        For: {item.applications.length > 0 ? item.applications.map(appName).join(', ') : 'All applications'}
                      </span>
                    </span>
                    <span className="flex items-center gap-3">
                      <span className={cn('text-[13px] font-medium', badge?.className ?? 'text-muted')}>Then: {badge?.label ?? item.action}</span>
                      <span className="text-[13px] font-medium text-primary">{readOnly ? 'View' : 'Edit'}</span>
                    </span>
                  </button>
                  {!readOnly && (
                    <button
                      type="button"
                      aria-label={`Remove ${item.name || 'policy'}`}
                      title="Remove policy"
                      onClick={() => setRemoving(position)}
                      className="inline-flex w-10 items-center justify-center rounded-lg border border-line bg-surface text-muted hover:border-danger hover:bg-danger-soft hover:text-danger"
                    >
                      <Trash2 size={16} aria-hidden="true" />
                    </button>
                  )}
                </li>
              )
            })}
          </ul>
        )}

        {problems.length > 0 && !showingLive && (
          <ul role="alert" aria-label="Problems" className="m-0 flex list-none flex-col gap-1 p-0 text-[13px] text-danger">
            {problems.map((problem, position) => (
              <li key={position}>
                {problem.line ? `Line ${problem.line}: ` : ''}
                {problem.message}
              </li>
            ))}
          </ul>
        )}
      </section>

      {publishing && set.draft && (
        <PublishDialog
          draft={set.draft}
          activeVersion={set.active?.version ?? null}
          onClose={() => setPublishing(false)}
          onPublished={(version) => {
            setPublishing(false)
            setSource('draft')
            setNotice(`Version ${version} is now live for all applications`)
          }}
        />
      )}

      {testing && (
        <Dialog title="Test your policies" width="lg" onClose={() => setTesting(false)}>
          <Simulator unsaved={dirty} />
        </Dialog>
      )}

      {editedRule && editing !== null && (
        <EditPolicyDialog
          rule={editedRule}
          index={editing}
          text={shown}
          onText={edit}
          onRemove={() => {
            setRemoving(editing)
            setEditing(null)
          }}
          problems={showingLive ? [] : problems}
          readOnly={readOnly}
          onClose={() => setEditing(null)}
        />
      )}

      {removedRule && removing !== null && (
        <ConfirmDialog
          title={`Remove ${removedRule.name || 'this policy'}?`}
          description="It is removed from your draft. What is live now does not change until you publish."
          confirmLabel="Remove policy"
          onConfirm={() => {
            edit(removeRule(text, removing))
            setRemoving(null)
          }}
          onClose={() => setRemoving(null)}
        />
      )}

      {adding && (
        <AddRuleDialog
          taken={draftParsed.rules.map((item) => item.name)}
          onClose={() => setAdding(false)}
          onAdd={(newRule) => {
            edit(addRule(text, newRule))
            setAdding(false)
          }}
        />
      )}
    </>
  )
}
