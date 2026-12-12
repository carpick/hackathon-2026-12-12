import { Check, ChevronDown, User, X } from 'lucide-react'
import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type FormEvent,
} from 'react'
import {
  listUsers,
  removeUser,
  touchUser,
  validateUserId,
  type UserRecord,
} from '../lib/userRegistry.ts'

export type UserSwitcherProps = {
  userId: string
  onSwitch: (userId: string) => void
}

export function UserSwitcher(props: UserSwitcherProps) {
  const { userId, onSwitch } = props
  const [open, setOpen] = useState(false)
  const [users, setUsers] = useState<UserRecord[]>([])
  const [draft, setDraft] = useState('')
  const [validationError, setValidationError] = useState<string | null>(null)
  const rootRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const menuId = useId()
  const errorId = useId()

  const refreshUsers = useCallback(async () => {
    const next = await listUsers()
    setUsers(next)
  }, [])

  const closeMenu = useCallback(() => {
    setOpen(false)
    setValidationError(null)
  }, [])

  const toggleOpen = useCallback(() => {
    if (open) {
      closeMenu()
      return
    }
    void listUsers().then(setUsers)
    setOpen(true)
  }, [closeMenu, open])

  useEffect(() => {
    if (!open) return
    const t = window.setTimeout(() => inputRef.current?.focus(), 0)
    return () => window.clearTimeout(t)
  }, [open])

  useEffect(() => {
    if (!open) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        closeMenu()
      }
    }
    const onPointerDown = (e: MouseEvent) => {
      const root = rootRef.current
      if (root && !root.contains(e.target as Node)) {
        closeMenu()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    document.addEventListener('mousedown', onPointerDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      document.removeEventListener('mousedown', onPointerDown)
    }
  }, [closeMenu, open])

  const commitSwitch = useCallback(
    async (raw: string) => {
      if (raw === '' || raw.trim() === '') {
        setValidationError('User ID cannot be empty')
        return
      }
      const result = validateUserId(raw)
      if (!result.ok) {
        setValidationError(result.message)
        return
      }
      setValidationError(null)
      await touchUser(result.id)
      onSwitch(result.id)
      setDraft('')
      setOpen(false)
      await refreshUsers()
    },
    [onSwitch, refreshUsers],
  )

  const onSelectSaved = useCallback(
    async (id: string) => {
      if (id === userId) {
        setOpen(false)
        return
      }
      await touchUser(id)
      onSwitch(id)
      setOpen(false)
      setValidationError(null)
      await refreshUsers()
    },
    [onSwitch, refreshUsers, userId],
  )

  const onRemove = useCallback(
    async (e: React.MouseEvent, id: string) => {
      e.preventDefault()
      e.stopPropagation()
      const nextActive = await removeUser(id)
      await refreshUsers()
      if (id === userId) {
        onSwitch(nextActive)
      }
    },
    [onSwitch, refreshUsers, userId],
  )

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    void commitSwitch(draft)
  }

  return (
    <div ref={rootRef} className="relative min-w-0 max-w-full">
      <button
        type="button"
        className="inline-flex max-w-full items-center gap-2 rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-sm text-zinc-100 outline-none ring-emerald-500/40 transition-colors hover:border-zinc-600 focus-visible:ring-2"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        aria-label={`Workspace ${userId}`}
        onClick={toggleOpen}
      >
        <User className="h-4 w-4 shrink-0 text-emerald-400" aria-hidden />
        <span className="min-w-0 truncate text-left" title={userId}>
          {userId}
        </span>
        <ChevronDown
          className={`h-4 w-4 shrink-0 text-zinc-500 transition-transform ${open ? 'rotate-180' : ''}`}
          aria-hidden
        />
        <span className="sr-only">Workspace</span>
      </button>

      {open ? (
        <div
          id={menuId}
          role="dialog"
          aria-label="Switch workspace"
          className="absolute right-0 z-50 mt-2 w-[min(100vw-2rem,18rem)] rounded-lg border border-zinc-700 bg-zinc-900 p-2 shadow-xl shadow-black/40"
        >
          <p className="px-2 py-1 text-xs font-medium uppercase tracking-wide text-zinc-500">
            Workspaces on this device
          </p>
          <ul className="max-h-48 overflow-y-auto py-1" role="list">
            {users.length === 0 ? (
              <li className="px-2 py-2 text-sm text-zinc-500">No saved workspaces yet</li>
            ) : (
              users.map((u) => {
                const active = u.id === userId
                return (
                  <li key={u.id} className="group flex min-w-0 items-center gap-0.5">
                    <button
                      type="button"
                      className={`flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-2 text-left text-sm transition-colors ${
                        active
                          ? 'bg-zinc-800 text-zinc-100'
                          : 'text-zinc-300 hover:bg-zinc-800/70'
                      }`}
                      onClick={() => void onSelectSaved(u.id)}
                    >
                      <Check
                        className={`h-4 w-4 shrink-0 ${active ? 'text-emerald-400 opacity-100' : 'opacity-0'}`}
                        aria-hidden
                      />
                      <span className="min-w-0 truncate" title={u.id}>
                        {u.id}
                      </span>
                    </button>
                    <button
                      type="button"
                      className="shrink-0 rounded p-1.5 text-zinc-500 opacity-0 transition-opacity hover:bg-zinc-700 hover:text-zinc-200 group-hover:opacity-100 focus:opacity-100"
                      aria-label={`Remove ${u.id} from this device`}
                      onClick={(e) => void onRemove(e, u.id)}
                    >
                      <X className="h-3.5 w-3.5" aria-hidden />
                    </button>
                  </li>
                )
              })
            )}
          </ul>

          <form
            className="mt-2 border-t border-zinc-800 pt-2"
            onSubmit={onSubmit}
          >
            <label className="block px-2 text-xs text-zinc-500" htmlFor="workspace-switch-input">
              Switch or add user
            </label>
            <div className="mt-1 flex gap-2 px-2 pb-1">
              <input
                ref={inputRef}
                id="workspace-switch-input"
                className="min-w-0 flex-1 rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1.5 text-sm text-zinc-100 outline-none ring-emerald-500/40 focus:ring-2"
                value={draft}
                onChange={(e) => {
                  setDraft(e.target.value)
                  if (validationError) setValidationError(null)
                }}
                spellCheck={false}
                autoComplete="off"
                aria-invalid={validationError ? true : undefined}
                aria-describedby={validationError ? errorId : undefined}
                placeholder="user-id"
              />
              <button
                type="submit"
                className="shrink-0 rounded-md bg-emerald-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-emerald-500"
              >
                Switch
              </button>
            </div>
            {validationError ? (
              <p id={errorId} className="px-2 pb-1 text-xs text-red-400" role="alert">
                {validationError}
              </p>
            ) : null}
          </form>
        </div>
      ) : null}
    </div>
  )
}