import { Activity, LayoutDashboard, Wrench } from 'lucide-react'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { api } from './api/client.ts'
import { UserSwitcher } from './components/UserSwitcher.tsx'
import { USER_ID_STORAGE_KEY } from './config.ts'
import { Dashboard } from './features/dashboard/Dashboard.tsx'
import { RuleBuilder } from './features/builder/RuleBuilder.tsx'
import {
  DEFAULT_USER_ID,
  initializeActiveUser,
  syncUserToUrl,
  touchUser,
} from './lib/userRegistry.ts'

type HealthState = 'loading' | 'ok' | 'error'

type Tab = 'dashboard' | 'rules'

function loadUserIdSync(): string {
  try {
    const stored = localStorage.getItem(USER_ID_STORAGE_KEY)
    const trimmed = stored?.trim()
    return trimmed || DEFAULT_USER_ID
  } catch {
    return DEFAULT_USER_ID
  }
}

export default function App() {
  const [health, setHealth] = useState<HealthState>('loading')
  const [userId, setUserId] = useState(loadUserIdSync)
  const [tab, setTab] = useState<Tab>('dashboard')
  const [rulesRefreshToken, setRulesRefreshToken] = useState(0)
  // The "Rule created" banner belongs to the user the rule was created for.
  const [createdRule, setCreatedRule] = useState<{
    userId: string
    ruleId: string
  } | null>(null)

  useEffect(() => {
    let cancelled = false
    void initializeActiveUser().then((id) => {
      if (!cancelled) setUserId(id)
    })
    return () => {
      cancelled = true
    }
  }, [])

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

  const onWorkspaceSwitch = useCallback((nextUserId: string) => {
    setUserId(nextUserId)
    setCreatedRule(null)
    syncUserToUrl(nextUserId)
    void touchUser(nextUserId)
  }, [])

  const onRuleCreated = useCallback((ruleId: string, ownerId: string) => {
    setRulesRefreshToken((t) => t + 1)
    setCreatedRule({ userId: ownerId, ruleId })
    setTab('dashboard')
  }, [])

  const healthDot =
    health === 'ok'
      ? 'bg-emerald-500'
      : health === 'error'
        ? 'bg-red-500'
        : 'bg-amber-400 animate-pulse'

  return (
    <div className="flex min-h-screen min-w-0 flex-col overflow-x-hidden">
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
          <div className="flex min-w-0 flex-wrap items-center gap-4">
            <div className="flex min-w-0 max-w-[min(100%,14rem)] items-center gap-2 text-sm text-zinc-400">
              <span className="shrink-0">Workspace</span>
              <UserSwitcher userId={userId} onSwitch={onWorkspaceSwitch} />
            </div>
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

      <main className="mx-auto w-full max-w-6xl min-w-0 flex-1 px-4 py-8">
        {tab === 'dashboard' ? (
          <Dashboard
            key={userId}
            userId={userId}
            onOpenBuilder={() => setTab('rules')}
            rulesRefreshToken={rulesRefreshToken}
            createdRuleId={
              createdRule?.userId === userId ? createdRule.ruleId : null
            }
            onDismissCreatedRule={() => setCreatedRule(null)}
          />
        ) : (
          <RuleBuilder userId={userId} onRuleCreated={onRuleCreated} />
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