import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { Button, EmptyState, SegmentedControl } from '../../../shared/components'
import { cn } from '../../../shared/cn'
import { paths } from '../../../shared/paths'
import { errorMessage } from '../../../shared/api'
import { useSaveDraft, useValidation, type PolicyProblem, type PolicySet } from '../api'
import { actionBadge, addRule, emptyPolicyText, parseRules } from '../rules'
import { useDebounced } from '../useDebounced'
import { AddRuleDialog } from './AddRuleDialog'
import { PublishDialog } from './PublishDialog'
import { ImpactPanel } from './ImpactPanel'
import { Simulator } from './Simulator'
import { RuleForm } from './RuleForm'
import { YamlEditor } from './YamlEditor'

const views = [
  { value: 'visual', label: 'Visual' },
  { value: 'yaml', label: 'YAML' },
] as const

const card = 'rounded-xl border border-line bg-surface'

export function Workspace({ set }: { set: PolicySet }) {
  const initial = set.draft?.source_yaml ?? set.active?.source_yaml ?? emptyPolicyText
  const readOnly = set.managed_by_file
  const save = useSaveDraft()
  const [text, setText] = useState(initial)
  const [saved, setSaved] = useState(initial)
  const [view, setView] = useState<'visual' | 'yaml'>('visual')
  const [selected, setSelected] = useState(0)
  const [adding, setAdding] = useState(false)
  const [publishing, setPublishing] = useState(false)
  const [notice, setNotice] = useState<string>()

  const parsed = useMemo(() => parseRules(text), [text])
  const settled = useDebounced(text)
  const validation = useValidation(!parsed.error && settled === text ? text : null)
  const problems: PolicyProblem[] = parsed.error
    ? [parsed.error]
    : settled === text && validation.data && !validation.data.valid
      ? validation.data.errors
      : []

  const dirty = text !== saved
  const rule = parsed.rules[Math.min(selected, parsed.rules.length - 1)]
  const index = rule ? parsed.rules.indexOf(rule) : -1

  function edit(next: string) {
    setNotice(undefined)
    save.reset()
    setText(next)
  }

  function submit() {
    setNotice(undefined)
    save.mutate(text, {
      onSuccess: (draft) => {
        setSaved(text)
        setNotice(`Draft saved as version ${draft.version}`)
      },
    })
  }

  const status = save.isError
    ? { text: errorMessage(save.error), tone: 'text-danger', alert: true }
    : dirty
      ? { text: 'Unsaved changes', tone: 'text-warning', alert: false }
      : notice
        ? { text: notice, tone: 'text-primary', alert: false }
        : set.draft
          ? { text: `Draft version ${set.draft.version}`, tone: 'text-muted', alert: false }
          : undefined

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <span className="text-[13px] text-muted">
          Policy set <strong className="font-semibold text-ink">{set.name}</strong> ·{' '}
          {set.active ? `version ${set.active.version}` : 'no published version yet'}
        </span>
        <div className="flex flex-wrap items-center gap-2.5">
          {status && (
            <span role={status.alert ? 'alert' : 'status'} className={cn('text-[13px]', status.tone)}>
              {status.text}
            </span>
          )}
          <Link to={`${paths.policies}/versions`} className="text-[13px] font-medium">
            Version history
          </Link>
          {!readOnly && (
            <>
              <Button onClick={submit} disabled={!dirty || save.isPending || problems.length > 0}>
                Save draft
              </Button>
              <Button
                variant="primary"
                onClick={() => setPublishing(true)}
                disabled={!set.draft || dirty || save.isPending}
              >
                Publish
              </Button>
            </>
          )}
        </div>
      </div>

      {readOnly && (
        <p className="m-0 rounded-[10px] bg-primary-soft px-3.5 py-3 text-[13px] text-secondary">
          Set in weir.yaml. Change the file to change these rules.
        </p>
      )}

      <div className="flex flex-wrap items-start gap-4">
        <section aria-labelledby="rule-list" className={cn(card, 'flex min-w-0 flex-[1_1_240px] flex-col gap-2 p-4')}>
          <h2 id="rule-list" className="m-0 mb-1 text-sm font-semibold">
            Rules, in priority order
          </h2>
          {parsed.rules.map((item, position) => {
            const badge = actionBadge[item.action]
            return (
              <button
                key={`${item.name}-${position}`}
                type="button"
                aria-pressed={position === index}
                onClick={() => setSelected(position)}
                className={cn(
                  'flex flex-col gap-1 rounded-lg border bg-surface px-3 py-2.5 text-left',
                  position === index ? 'border-primary-line bg-primary-tint' : 'border-line',
                )}
              >
                <span className="font-mono text-[13px] font-semibold">{item.name || 'Unnamed rule'}</span>
                <span className={cn('text-xs', badge?.className ?? 'text-muted')}>{badge?.label ?? item.action}</span>
              </button>
            )
          })}
          {parsed.rules.length === 0 && <p className="m-0 text-[13px] text-muted">No rules yet. With none, the mode defaults apply.</p>}
          {!readOnly && (
            <button
              type="button"
              onClick={() => setAdding(true)}
              disabled={Boolean(parsed.error)}
              className="rounded-lg border border-dashed border-[#C9D2DF] bg-surface px-3 py-2.5 text-left text-[13px] font-medium text-primary disabled:text-muted"
            >
              Add rule
            </button>
          )}
        </section>

        <section aria-labelledby="rule-edit" className={cn(card, 'flex min-w-0 flex-[2_1_380px] flex-col gap-4 p-5')}>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 id="rule-edit" className="m-0 font-mono text-base font-semibold">
              {view === 'yaml' ? 'policies.yaml' : (rule?.name ?? 'No rule selected')}
            </h2>
            <SegmentedControl label="Editor view" options={views} value={view} onChange={setView} size="md" />
          </div>

          {view === 'yaml' ? (
            <YamlEditor value={text} onChange={edit} readOnly={readOnly} label="Policy YAML" />
          ) : parsed.error ? (
            <p role="alert" className="m-0 text-sm text-danger">
              The YAML has an error, so the form is not available. Fix it in the YAML view.
            </p>
          ) : rule ? (
            <RuleForm rule={rule} index={index} text={text} onText={edit} readOnly={readOnly} />
          ) : (
            <EmptyState
              title="No rules yet"
              description="Add a rule to decide what a request may send, and where."
              action={
                !readOnly && (
                  <Button variant="primary" onClick={() => setAdding(true)}>
                    Add rule
                  </Button>
                )
              }
            />
          )}

          {problems.length > 0 && (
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
      </div>

      <div className="flex flex-wrap items-start gap-4">
        <div className="flex min-w-0 flex-[1_1_240px] flex-col gap-4">
          <ImpactPanel hasDraft={Boolean(set.draft)} />
        </div>
        <div className="flex min-w-0 flex-[2_1_380px] flex-col">
          <Simulator />
        </div>
      </div>

      {publishing && set.draft && (
        <PublishDialog
          draft={set.draft}
          activeVersion={set.active?.version ?? null}
          onClose={() => setPublishing(false)}
          onPublished={(version) => {
            setPublishing(false)
            setNotice(`Version ${version} is now active for all applications`)
          }}
        />
      )}

      {adding && (
        <AddRuleDialog
          taken={parsed.rules.map((item) => item.name)}
          onClose={() => setAdding(false)}
          onAdd={(newRule) => {
            edit(addRule(text, newRule))
            setSelected(parsed.rules.length)
            setAdding(false)
          }}
        />
      )}
    </>
  )
}
