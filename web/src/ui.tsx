import { useEffect, useState, type ReactNode } from 'react'
import { api } from './api'

export function Ring({ pct, size, stroke, color = 'var(--blue)', track = 'var(--gray-fill)' }: {
  pct: number; size: number; stroke: number; color?: string; track?: string
}) {
  const r = (size - stroke) / 2
  const c = 2 * Math.PI * r
  const len = Math.min(1, pct) * c
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
      <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke={track} strokeWidth={stroke} />
      {pct > 0 && <circle className="ring-progress" cx={size / 2} cy={size / 2} r={r} fill="none" stroke={color} strokeWidth={stroke}
        strokeLinecap="round" strokeDasharray={`${len} ${c}`} transform={`rotate(-90 ${size / 2} ${size / 2})`} />}
    </svg>
  )
}

export const icons = {
  home: 'M3 11l9-7 9 7M5 10v10h5v-6h4v6h5V10',
  career: 'M4 8h16v11H4zM9 8V5h6v3M4 13h16',
  health: 'M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z',
  finances: 'M4 19h16M6 16V10M10 16V6M14 16v-4M18 16V8',
}

export function Icon({ d, size = 20, width = 1.8 }: { d: string; size?: number; width?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" strokeWidth={width} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={d} />
    </svg>
  )
}

export function Star() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="#FFD60A" aria-hidden="true">
      <path d="M12 2.5l2.9 6.1 6.6.8-4.9 4.6 1.3 6.6L12 17.3l-5.9 3.3 1.3-6.6-4.9-4.6 6.6-.8z" />
    </svg>
  )
}

const navItems = [
  { key: 'home', label: 'Home', href: '/' },
  { key: 'career', label: 'Career', href: '/career' },
  { key: 'health', label: 'Health', href: '/health', soon: true },
  { key: 'finances', label: 'Finances', href: '/finances', soon: true },
] as const

export function navigate(href: string) {
  if (href === window.location.pathname) return
  window.history.pushState({}, '', href)
  window.dispatchEvent(new PopStateEvent('popstate'))
  window.scrollTo(0, 0)
}

export function Link({ href, className, children, ...rest }: { href: string; className?: string; children: ReactNode } & Record<string, unknown>) {
  return (
    <a href={href} className={className} {...rest} onClick={(e) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
      e.preventDefault()
      navigate(href)
    }}>{children}</a>
  )
}

function ClaudePill() {
  const [pct, setPct] = useState<number | null>(null)
  useEffect(() => {
    const load = () => api.limits().then((r) => setPct(r.session_pct)).catch(() => {})
    load()
    const t = setInterval(load, 60_000)
    return () => clearInterval(t)
  }, [])
  const label = pct === null ? 'no data yet' : `${pct}%`
  return (
    <Link href="/usage" className="claude-pill" aria-label={`Claude usage: ${pct === null ? 'no data yet' : pct + '% of this session used'}`}>
      <Ring pct={(pct ?? 0) / 100} size={20} stroke={3} />
      Claude
      <span className="pct">{label}</span>
    </Link>
  )
}

export function Layout({ active, appName, children }: { active: string; appName: string; children: ReactNode }) {
  useEffect(() => {
    const page = navItems.find((n) => n.key === active)?.label ?? (active === 'usage' ? 'Claude usage' : '')
    document.title = page ? `${page} — ${appName}` : appName
  }, [active, appName])
  return (
    <div className="shell">
      <nav className="nav" aria-label="Main">
        <Link href="/" className="brand">
          <span className="brand-mark"><Star /></span>
          <span className="brand-name">{appName}</span>
        </Link>
        <div className="nav-list">
          {navItems.map((n) => (
            <Link key={n.key} href={n.href} className="nav-item" aria-current={n.key === active ? 'page' : undefined}>
              <Icon d={icons[n.key]} />
              <span>{n.label}</span>
              {'soon' in n && <span className="soon">Soon</span>}
            </Link>
          ))}
        </div>
        <div className="nav-foot">
          <strong>Weekly review</strong>
          <span>Sundays · 20 min</span>
        </div>
      </nav>
      <main className="main">
        <div className="topbar"><ClaudePill /></div>
        {children}
      </main>
    </div>
  )
}

/** Loads data with a refresh function; re-fetches when the window regains focus. */
export function useData<T>(load: () => Promise<T>) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const refresh = () => load().then((d) => { setData(d); setError('') }).catch((e: Error) => setError(e.message))
  useEffect(() => {
    refresh()
    const onFocus = () => refresh()
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return { data, error, refresh, setData }
}

export function Problem({ error }: { error: string }) {
  if (!error) return null
  return <p className="hint error" role="alert">{error}</p>
}
