import { Plus, Trash2 } from 'lucide-react'
import type { ReactNode } from 'react'
import type { Condition, Operator } from '../../api/types.ts'
import { ENABLE_NEWS_RULES } from '../../config.ts'
import { OPERATORS } from './constants.ts'
import {
  type ConditionPath,
  addChildComparison,
  addChildGroup,
  addChildNews,
  getNodeAtPath,
  groupLogic,
  groupChildren,
  isGroup,
  removeChild,
  setGroupLogic,
  updateComparisonAt,
  updateNewsAt,
  type GroupLogic,
} from './ast.ts'
import { OperandEditor } from './OperandEditor.tsx'

export function ConditionTree(props: {
  root: Condition
  onChange: (next: Condition) => void
  path?: ConditionPath
}) {
  const path = props.path ?? []
  const root = props.root
  const node = getNodeAtPath(root, path)

  if ('news' in node) {
    return (
      <div className="rounded-md border border-amber-900/50 bg-amber-950/20 p-3">
        <SectionTitle>News alert</SectionTitle>
        <label className="mt-2 flex flex-col gap-1 text-xs text-zinc-400">
          Contains (optional)
          <input
            className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-sm text-zinc-100"
            value={node.news.contains ?? ''}
            onChange={(e) =>
              props.onChange(updateNewsAt(root, path, e.target.value))
            }
            placeholder="keyword filter"
          />
        </label>
      </div>
    )
  }

  if (isGroup(node)) {
    const logic = groupLogic(node) ?? 'all'
    const children = groupChildren(node) ?? []
    return (
      <div className="rounded-lg border border-zinc-800 bg-zinc-900/30 p-3">
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <select
            className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-xs font-semibold uppercase tracking-wide text-emerald-300"
            value={logic}
            onChange={(e) =>
              props.onChange(
                setGroupLogic(root, path, e.target.value as GroupLogic),
              )
            }
            aria-label="Group logic"
          >
            <option value="all">ALL (AND)</option>
            <option value="any">ANY (OR)</option>
          </select>
          <div className="flex flex-wrap gap-1">
            <ActionChip
              label="Compare"
              onClick={() => props.onChange(addChildComparison(root, path))}
            />
            <ActionChip
              label="AND group"
              onClick={() => props.onChange(addChildGroup(root, path, 'all'))}
            />
            <ActionChip
              label="OR group"
              onClick={() => props.onChange(addChildGroup(root, path, 'any'))}
            />
            {ENABLE_NEWS_RULES && (
              <ActionChip
                label="News"
                onClick={() => props.onChange(addChildNews(root, path))}
              />
            )}
          </div>
        </div>
        <div className="flex flex-col gap-3">
          {children.map((_, idx) => (
            <div key={pathKey(path, idx)} className="relative pl-2">
              <div className="absolute left-0 top-3 h-[calc(100%-1.5rem)] w-px bg-zinc-700" />
              <div className="mb-1 flex justify-end">
                {children.length > 1 && (
                  <button
                    type="button"
                    className="inline-flex items-center gap-1 text-xs text-red-400 hover:text-red-300"
                    onClick={() =>
                      props.onChange(removeChild(root, path, idx))
                    }
                  >
                    <Trash2 className="h-3 w-3" />
                    Remove
                  </button>
                )}
              </div>
              <ConditionTree
                root={root}
                path={[...path, idx]}
                onChange={props.onChange}
              />
            </div>
          ))}
        </div>
      </div>
    )
  }

  if ('left' in node) {
    return (
      <div className="grid gap-3 md:grid-cols-[1fr_auto_1fr] md:items-start">
        <OperandEditor
          operand={node.left}
          onChange={(left) =>
            props.onChange(updateComparisonAt(root, path, { left }))
          }
        />
        <select
          className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-2 text-sm text-zinc-100 md:mt-6"
          value={node.op}
          onChange={(e) =>
            props.onChange(
              updateComparisonAt(root, path, {
                op: e.target.value as Operator,
              }),
            )
          }
          aria-label="Operator"
        >
          {OPERATORS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
        <OperandEditor
          operand={node.right}
          onChange={(right) =>
            props.onChange(updateComparisonAt(root, path, { right }))
          }
        />
      </div>
    )
  }

  return null
}

function pathKey(path: ConditionPath, idx: number): string {
  return [...path, idx].join('.')
}

function SectionTitle(props: { children: ReactNode }) {
  return (
    <p className="text-xs font-semibold uppercase tracking-wide text-amber-200/90">
      {props.children}
    </p>
  )
}

function ActionChip(props: { label: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      className="inline-flex items-center gap-1 rounded-md border border-zinc-700 px-2 py-0.5 text-xs text-zinc-300 hover:bg-zinc-800"
    >
      <Plus className="h-3 w-3" />
      {props.label}
    </button>
  )
}