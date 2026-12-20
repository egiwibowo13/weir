import { Button, Dialog } from '../../../shared/components'
import type { PolicyProblem } from '../api'
import type { Rule } from '../rules'
import { RuleForm } from './RuleForm'

interface EditPolicyDialogProps {
  rule: Rule
  index: number
  text: string
  onText: (text: string) => void
  onRemove: () => void
  problems: PolicyProblem[]
  readOnly: boolean
  onClose: () => void
}

/** One policy in a window. Every change is kept in the draft right away. */
export function EditPolicyDialog({ rule, index, text, onText, onRemove, problems, readOnly, onClose }: EditPolicyDialogProps) {
  return (
    <Dialog title={rule.name || 'Unnamed policy'} width="lg" onClose={onClose}>
      <RuleForm rule={rule} index={index} text={text} onText={onText} onRemove={onRemove} readOnly={readOnly} />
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
      <div className="flex flex-wrap items-center justify-end gap-3">
        {!readOnly && <span className="text-xs text-muted">Changes stay in your draft until you publish.</span>}
        <Button variant="primary" onClick={onClose}>
          Done
        </Button>
      </div>
    </Dialog>
  )
}
