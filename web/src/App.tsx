import { Activity, Bell, LayoutDashboard, Wrench } from 'lucide-react'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { api } from './api/client.ts'
import { USER_ID_STORAGE_KEY } from './config.ts'

type HealthState = 'loading' | 'ok' | 'error'

type Tab = 'dashboard' | 'rules'

function loadUserId(): string {
  try {
    const stored = localStorage.getItem(USER_ID_STORAGE_KEY)
    const trimmed = stored?.trim()
    return trimmed || 'demo-user'
  } catch {
    return 'demo-user'
  }
}

export default function App() {
  const [health, setHealth] = useState<HealthState>('loading')
  const [userId, setUserId] = useState(loadUserId)
  const [tab, setTab] = useState<Tab>('dashboard')

  useEffect(() => {
    let cancelled = false
    void api.checkHealth().then(
      () => {
        if (!cancelled) setHealth('ok')
      },
      () => {
        if (!cancelled) setHealth('error')
      },
    )
    return () => {
      cancelled = true
    }
  }, [])

  const onUserIdChange = useCallback((value: string) => {
    const next = value.trim() || 'demo-user'
    setUserId(next)
    try {
      localStorage.setItem(USER_ID_STORAGE_KEY, next)
    } catch {
      /* ignore quota / private mode */
    }
  }, [])

  const healthDot =
    health === 'ok'
      ? 'bg-emerald-500'
      : health === 'error'
        ? 'bg-red-500'
        : 'bg-amber-400 animate-pulse'

  return (
    <div className="flex min-h-screen flex-col">
      <header className="border-b border-zinc-800 bg-zinc-900/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-4 py-3">
          <div className="flex items-center gap-3">
            <Activity className="h-6 w-6 text-emerald-400" aria-hidden />
            <div>
              <p className="text-sm font-semibold tracking-wide text-zinc-100">
                Alert Engine
              </p>
              <p className="text-xs text-zinc-500">Trader alert rules &amp; monitoring</p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <label className="flex items-center gap-2 text-sm text-zinc-400">
              <span>User</span>
              <input
                className="w-40 rounded-md border border-zinc-700 bg-zinc-950 px-2 py-1 text-sm text-zinc-100 outline-none ring-emerald-500/40 focus:ring-2"
                value={userId}
                onChange={(e) => onUserIdChange(e.target.value)}
                spellCheck={false}
                aria-label="User ID"
              />
            </label>
            <span className="inline-flex items-center gap-2 rounded-full border border-zinc-800 px-3 py-1 text-xs text-zinc-300">
              <span
                className={`h-2 w-2 rounded-full ${healthDot}`}
                aria-hidden
              />
              <span>
                API{' '}
                {health === 'ok'
                  ? 'healthy'
                  : health === 'error'
                    ? 'unreachable'
                    : 'checking…'}
              </span>
            </span>
          </div>
        </div>
        <nav className="mx-auto flex max-w-6xl gap-1 px-4 pb-2">
          <NavButton
            active={tab === 'dashboard'}
            icon={<LayoutDashboard className="h-4 w-4" />}
            label="Dashboard / Alerts"
            onClick={() => setTab('dashboard')}
          />
          <NavButton
            active={tab === 'rules'}
            icon={<Wrench className="h-4 w-4" />}
            label="Rule Builder"
            onClick={() => setTab('rules')}
          />
        </nav>
      </header>

      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8">
        {tab === 'dashboard' ? (
          <Placeholder
            icon={<Bell className="h-10 w-10 text-zinc-600" />}
            title="Dashboard &amp; Alerts"
            description="Live alerts for your rules will appear here (issue #2). Polling uses /users/{user_id}/alerts with a since timestamp."
            userHint={userId}
          />
        ) : (
          <Placeholder
            icon={<Wrench className="h-10 w-10 text-zinc-600" />}
            title="Rule Builder"
            description="Visual rule composer for conditions, symbols, and modes ships in issue #3. Typed client helpers in src/api and src/domain are ready."
            userHint={userId}
          />
        )}
      </main>

      <footer className="border-t border-zinc-900 py-4 text-center text-xs text-zinc-600">
        API docs at{' '}
        <a className="text-emerald-500 hover:underline" href="/docs">
          /docs
        </a>
      </footer>
    </div>
  )
}

function NavButton(props: {
  active: boolean
  icon: ReactNode
  label: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      className={`inline-flex items-center gap-2 rounded-md px-3 py-2 text-sm font-medium transition-colors ${
        props.active
          ? 'bg-zinc-800 text-zinc-100'
          : 'text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200'
      }`}
    >
      {props.icon}
      {props.label}
    </button>
  )
}

function Placeholder(props: {
  icon: ReactNode
  title: string
  description: string
  userHint: string
}) {
  return (
    <section className="rounded-xl border border-zinc-800 bg-zinc-900/40 p-8 text-center">
      <div className="mb-4 flex justify-center">{props.icon}</div>
      <h2 className="text-lg font-semibold text-zinc-100">{props.title}</h2>
      <p className="mx-auto mt-2 max-w-xl text-sm leading-relaxed text-zinc-400">
        {props.description}
      </p>
      <p className="mt-4 text-xs text-zinc-500">
        Active user:{' '}
        <code className="rounded bg-zinc-950 px-1 py-0.5 text-zinc-300">
          {props.userHint}
        </code>
      </p>
    </section>
  )
}