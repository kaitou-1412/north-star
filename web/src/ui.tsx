import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { api, connection, type Pill } from './api'

// ---------- small pieces ----------

/** True while the media query matches; follows window resizes. */
export function useMediaQuery(query: string) {
  const [on, setOn] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const mq = window.matchMedia(query)
    const onChange = () => setOn(mq.matches)
    onChange()
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [query])
  return on
}

export function Ring({ pct, size, stroke, color = 'var(--accent)', track = 'var(--fill-strong)', tick }: {
  pct: number; size: number; stroke: number; color?: string; track?: string; tick?: number | null
}) {
  const r = (size - stroke) / 2
  const c = 2 * Math.PI * r
  const len = Math.min(1, Math.max(0, pct)) * c
  const mid = size / 2
  let tickLine = null
  if (tick != null && tick > 0) {
    const a = Math.min(1, tick) * 2 * Math.PI
    const p = (rr: number) => [mid + rr * Math.sin(a), mid - rr * Math.cos(a)]
    const [x1, y1] = p(r - stroke / 2 - 2)
    const [x2, y2] = p(r + stroke / 2 + 2.5)
    tickLine = <line x1={x1} y1={y1} x2={x2} y2={y2} stroke="var(--ink)" strokeWidth={2.5} strokeLinecap="round" />
  }
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
      <circle cx={mid} cy={mid} r={r} fill="none" stroke={track} strokeWidth={stroke} />
      {pct > 0 && <circle className="ring-progress" cx={mid} cy={mid} r={r} fill="none" stroke={color} strokeWidth={stroke}
        strokeLinecap="round" strokeDasharray={`${len} ${c}`} transform={`rotate(-90 ${mid} ${mid})`} />}
      {tickLine}
    </svg>
  )
}

export const icons = {
  home: 'M3 11l9-7 9 7M5 10v10h5v-6h4v6h5V10',
  career: 'M4 8h16v11H4zM9 8V5h6v3M4 13h16',
  prep: 'M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3zM5 17a3 3 0 0 1 3-3h11M9 8h6',
  ai: 'M11 3.5l1.7 4.6 4.6 1.7-4.6 1.7-1.7 4.6-1.7-4.6-4.6-1.7 4.6-1.7zM18 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z',
  health: 'M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z',
  finances: 'M4 19h16M6 16V10M10 16V6M14 16v-4M18 16V8',
  projects: 'M12 3l9 4.5-9 4.5-9-4.5zM3 12l9 4.5 9-4.5M3 16.5l9 4.5 9-4.5',
  me: 'M12 4.5a3.5 3.5 0 1 1 0 7 3.5 3.5 0 0 1 0-7zM5 20a7 7 0 0 1 14 0',
}

export function Icon({ d, size = 20, width = 1.8 }: { d: string; size?: number; width?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={width} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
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

export function WarnIcon() {
  return (
    <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true" style={{ flex: 'none', marginTop: 1 }}>
      <circle cx="12" cy="12" r="11" fill="var(--warn)" />
      <path d="M12 6.5v7" stroke="var(--card)" strokeWidth="2.4" strokeLinecap="round" />
      <circle cx="12" cy="17.3" r="1.4" fill="var(--card)" />
    </svg>
  )
}

export function Chevron({ rotate = 0 }: { rotate?: number }) {
  return (
    <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round"
      aria-hidden="true" style={{ flex: 'none', transform: `rotate(${rotate}deg)` }}><path d="M9 6l6 6-6 6" /></svg>
  )
}

export function fmtMin(m: number) {
  if (m < 60) return `${m} min`
  return m % 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m / 60} h`
}

export function shortDate(d: string) {
  if (!d) return 'Unknown'
  const dt = new Date(d + 'T00:00:00')
  return dt.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
}

export function CopyButton({ text }: { text: string }) {
  const [done, setDone] = useState(false)
  return (
    <button type="button" className="link-btn small" onClick={() => {
      navigator.clipboard?.writeText(text).then(() => { setDone(true); setTimeout(() => setDone(false), 2000) }).catch(() => {})
    }}>{done ? 'Copied' : 'Copy'}</button>
  )
}

// ---------- routing ----------

export function navigate(href: string) {
  if (href.startsWith('#')) {
    document.getElementById(href.slice(1))?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    return
  }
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

// ---------- appearance ----------

type Mode = 'auto' | 'scheduled' | 'light' | 'dark'
type Appearance = { mode: Mode; from: string; to: string }
const apKey = 'north-star.appearance'

function loadAppearance(): Appearance {
  try {
    const v = JSON.parse(localStorage.getItem(apKey) || '{}')
    return { mode: v.mode ?? 'auto', from: v.from ?? '18:00', to: v.to ?? '06:00' }
  } catch {
    return { mode: 'auto', from: '18:00', to: '06:00' }
  }
}

function inWindow(from: string, to: string, now = new Date()) {
  const m = now.getHours() * 60 + now.getMinutes()
  const [fh, fm] = from.split(':').map(Number)
  const [th, tm] = to.split(':').map(Number)
  const f = fh * 60 + fm, t = th * 60 + tm
  return f <= t ? m >= f && m < t : m >= f || m < t
}

function resolveTheme(a: Appearance): 'light' | 'dark' {
  switch (a.mode) {
    case 'light': return 'light'
    case 'dark': return 'dark'
    case 'scheduled': return inWindow(a.from, a.to) ? 'dark' : 'light'
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

function useAppearance() {
  const [ap, setAp] = useState<Appearance>(loadAppearance)
  useEffect(() => {
    const apply = () => { document.documentElement.dataset.theme = resolveTheme(ap) }
    apply()
    localStorage.setItem(apKey, JSON.stringify(ap))
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    mq.addEventListener('change', apply)
    const t = setInterval(apply, 60_000)
    return () => { mq.removeEventListener('change', apply); clearInterval(t) }
  }, [ap])
  return [ap, setAp] as const
}

function AppearanceMenu() {
  const [ap, setAp] = useAppearance()
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    if (!open) return
    const onDoc = (e: MouseEvent) => { if (!ref.current?.contains(e.target as Node)) setOpen(false) }
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('mousedown', onDoc)
    document.addEventListener('keydown', onKey)
    return () => { document.removeEventListener('mousedown', onDoc); document.removeEventListener('keydown', onKey) }
  }, [open])
  const options: { mode: Mode; label: string; hint: string }[] = [
    { mode: 'auto', label: 'Automatic', hint: 'Matches your Mac. Set macOS to Auto to switch at sunset.' },
    { mode: 'scheduled', label: 'Scheduled', hint: `Dark from ${fmtClock(ap.from)} to ${fmtClock(ap.to)}, your local time.` },
    { mode: 'light', label: 'Light', hint: 'Always light.' },
    { mode: 'dark', label: 'Dark', hint: 'Always dark.' },
  ]
  return (
    <span ref={ref} className="menu-anchor">
      <button type="button" className="round-btn" aria-label="Appearance" aria-expanded={open} aria-haspopup="menu" title="Appearance" onClick={() => setOpen(!open)}>
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true"><circle cx="12" cy="12" r="8" /><path d="M12 4a8 8 0 0 0 0 16z" fill="currentColor" /></svg>
      </button>
      {open && (
        <div className="menu" role="menu" aria-label="Appearance">
          <span className="menu-label">Appearance</span>
          {options.map((o) => (
            <div key={o.mode} role="menuitemradio" aria-checked={ap.mode === o.mode} tabIndex={0} className="menu-item"
              onClick={() => setAp({ ...ap, mode: o.mode })}
              onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); setAp({ ...ap, mode: o.mode }) } }}>
              <span className="mark">{ap.mode === o.mode ? '✓' : ''}</span>
              <span>
                <strong>{o.label}</strong>
                <span className="hint2">{o.hint}</span>
                {o.mode === 'scheduled' && ap.mode === 'scheduled' && (
                  <span className="times" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                    <label>From <input type="time" value={ap.from} onChange={(e) => e.target.value && setAp({ ...ap, from: e.target.value })} /></label>
                    <label>to <input type="time" value={ap.to} onChange={(e) => e.target.value && setAp({ ...ap, to: e.target.value })} /></label>
                  </span>
                )}
              </span>
            </div>
          ))}
        </div>
      )}
    </span>
  )
}

function fmtClock(hhmm: string) {
  const [h, m] = hhmm.split(':').map(Number)
  const d = new Date()
  d.setHours(h, m, 0, 0)
  return d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })
}

// ---------- Claude button ----------

export function usePill() {
  const [p, setP] = useState<Pill | null>(null)
  useEffect(() => {
    const load = () => api.limits().then(setP).catch(() => {})
    load()
    const t = setInterval(load, 60_000)
    window.addEventListener('focus', load)
    return () => { clearInterval(t); window.removeEventListener('focus', load) }
  }, [])
  return p
}

function ClaudePill() {
  const p = usePill()
  const pct = p?.has_data ? p.pct : 0
  const ring = p?.tone === 'out' ? 'var(--bad)' : p?.tone === 'low' ? 'var(--warn)' : 'var(--accent)'
  const cls = ['claude-pill', p?.tone !== 'ok' ? p?.tone : '', p?.stale ? 'stale' : ''].filter(Boolean).join(' ')
  return (
    <Link href="/usage" className={cls} aria-label={p?.aria ?? 'Claude usage'}>
      <Ring pct={pct / 100} size={20} stroke={3} color={ring} />
      Claude
      <span className="pct">{p ? p.text : '…'}</span>
    </Link>
  )
}

// ---------- layout ----------

const navItems = [
  { key: 'home', label: 'Home', href: '/', icon: icons.home },
  { key: 'career', label: 'Career', href: '/career', icon: icons.career },
  { key: 'prep', label: 'Interview prep', href: '/prep', icon: icons.prep, sub: true },
  { key: 'ai', label: 'AI engineering', href: '/ai', icon: icons.ai, sub: true, soonKey: 'ai' },
  { key: 'projects', label: 'Projects', href: '/projects', icon: icons.projects, sub: true },
  { key: 'health', label: 'Health', href: '/health', icon: icons.health, soon: true },
  { key: 'finances', label: 'Finances', href: '/finances', icon: icons.finances, soon: true },
  { key: 'about', label: 'About me', href: '/about', icon: icons.me },
]

const pinKey = 'north-star.sidebar'

function Nav({ active, appName, aiSoon, peek, onLeave }: { active: string; appName: string; aiSoon: boolean; peek?: boolean; onLeave?: () => void }) {
  return (
    <nav className={'nav' + (peek ? ' peek' : '')} aria-label="Main" onMouseLeave={onLeave}>
      <div className="brand-row">
        <Link href="/" className="brand"><span className="brand-mark"><Star /></span><span className="brand-name">{appName}</span></Link>
      </div>
      <div className="nav-list">
        {navItems.map((n) => (
          <Link key={n.key} href={n.href} className={'nav-item' + (n.sub ? ' sub' : '')} aria-current={n.key === active ? 'page' : undefined}>
            <Icon d={n.icon} />
            <span className="flex">{n.label}</span>
            {(n.soon || (n.soonKey === 'ai' && aiSoon)) && <span className="soon">Soon</span>}
          </Link>
        ))}
      </div>
      <div className="nav-foot"><strong>Weekly review</strong><span>Sundays · 20 min</span></div>
    </nav>
  )
}

export function Layout({ active, appName, aiSoon, children }: { active: string; appName: string; aiSoon: boolean; children: ReactNode }) {
  const focusPage = active === 'prep'
  const [pinned, setPinned] = useState(() => {
    if (window.innerWidth < 1100 || focusPage) return false
    return localStorage.getItem(pinKey) !== 'hidden'
  })
  const [peek, setPeek] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const online = useOnline()

  useEffect(() => {
    setPeek(false)
    if (focusPage) setPinned(false)
    else if (window.innerWidth >= 1100) setPinned(localStorage.getItem(pinKey) !== 'hidden')
  }, [focusPage])

  // Below 1100 px the sidebar is a temporary menu (it stacks above the page or
  // squeezes it), so choosing a page closes it, as a menu would.
  useEffect(() => {
    if (window.innerWidth < 1100) { setPinned(false); setPeek(false) }
  }, [active])

  const toggle = useCallback(() => {
    clearTimeout(timer.current)
    setPeek(false)
    setPinned((p) => {
      const next = !p
      // Only a wide window's choice is remembered: closing the temporary menu
      // in a narrow window must not hide the sidebar next time the window is wide.
      if (!focusPage && window.innerWidth >= 1100) localStorage.setItem(pinKey, next ? 'shown' : 'hidden')
      return next
    })
  }, [focusPage])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === '\\') { e.preventDefault(); toggle() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [toggle])

  useEffect(() => {
    const page = navItems.find((n) => n.key === active)?.label ?? (active === 'usage' ? 'Claude usage' : '')
    document.title = page ? `${page} · ${appName}` : appName
  }, [active, appName])

  const label = pinned ? 'Hide sidebar' : peek ? 'Keep sidebar open' : 'Show sidebar'
  return (
    <div className="shell">
      <button type="button" className="nav-toggle" aria-label={label} title={label + ' (⌘\\)'} onClick={toggle}>
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="3" /><path d="M9 4v16" /></svg>
      </button>
      {pinned && <Nav active={active} appName={appName} aiSoon={aiSoon} />}
      {!pinned && (
        <div className="peek-edge" aria-hidden="true"
          onMouseEnter={() => { clearTimeout(timer.current); timer.current = setTimeout(() => setPeek(true), 150) }}
          onMouseLeave={() => clearTimeout(timer.current)} />
      )}
      {!pinned && peek && <Nav active={active} appName={appName} aiSoon={aiSoon} peek onLeave={() => setPeek(false)} />}
      <main className="main">
        <div className="topbar"><AppearanceMenu /><ClaudePill /></div>
        {!online && <OfflineBanner />}
        {children}
      </main>
    </div>
  )
}

// ---------- states ----------

export function useOnline() {
  const [on, setOn] = useState(connection.online())
  useEffect(() => connection.subscribe(setOn), [])
  return on
}

function OfflineBanner() {
  const { command, managed } = connection.restart()
  return (
    <div className="offline">
      <div className="banner" role="alert">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="var(--warn)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M2 8.8a15 15 0 0 1 20 0M5.5 12.5a10 10 0 0 1 13 0M9 16.1a5 5 0 0 1 6 0M12 20h.01M3 3l18 18" /></svg>
        <div className="banner-body">
          <p className="title2">North Star isn’t running</p>
          <p>{managed
            ? 'Changes can’t be saved until it’s back. It restarts by itself within 30 seconds. If this stays, restart it in Terminal; the log is server.log in your North Star data folder. This page reconnects by itself.'
            : 'Changes can’t be saved until it’s back. Start it in Terminal from the north-star folder, and this page reconnects by itself.'}</p>
          <div className="cmd-row">
            <code className="cmd">{command}</code>
            <CopyButton text={command} />
            <button type="button" className="link-btn small" onClick={() => connection.retry()}>Try now</button>
          </div>
        </div>
      </div>
    </div>
  )
}

export function SectionError({ what, error, retry }: { what: string; error: string; retry: () => void }) {
  return (
    <div className="card section-error" role="alert">
      <p className="title2">Couldn’t load {what}</p>
      <p>{error.startsWith('North Star') ? error : 'North Star answered with an error. Your data is safe; nothing was changed.'}</p>
      <div className="btn-row" style={{ marginTop: 8 }}>
        <button type="button" className="pill primary small" onClick={retry}>Try again</button>
        {!error.startsWith('North Star') && <span className="meta">{error}</span>}
      </div>
    </div>
  )
}

export function Skeleton({ blocks = 3 }: { blocks?: number }) {
  return (
    <div className="skeleton" role="status" aria-label="Loading">
      <div className="stack" style={{ gap: 10 }}>
        <div className="sk" style={{ width: '30%', height: 12 }} />
        <div className="sk" style={{ width: '55%', height: 30, borderRadius: 8 }} />
        <div className="sk" style={{ width: '80%', height: 14 }} />
      </div>
      {Array.from({ length: blocks }).map((_, i) => (
        <div key={i} className="card sk-card">
          <div className="sk" style={{ width: '25%', height: 10 }} />
          <div className="sk" style={{ width: '70%', height: 18, borderRadius: 8 }} />
          <div className="sk" style={{ width: '45%', height: 10 }} />
        </div>
      ))}
    </div>
  )
}

/** Loads data with a refresh function. Re-fetches on window focus and when the
 * server comes back. `slow` turns true only if the first load takes over 300 ms,
 * so a fast local load never flashes a skeleton. */
export function useData<T>(load: () => Promise<T>) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState('')
  const [slow, setSlow] = useState(false)
  const loadRef = useRef(load)
  loadRef.current = load
  const refresh = useCallback(() => loadRef.current().then((d) => { setData(d); setError('') }).catch((e: Error) => setError(e.message)), [])
  useEffect(() => {
    const t = setTimeout(() => setSlow(true), 300)
    refresh().finally(() => clearTimeout(t))
    const onFocus = () => { refresh() }
    window.addEventListener('focus', onFocus)
    const unsub = connection.subscribe((on) => { if (on) refresh() })
    return () => { clearTimeout(t); window.removeEventListener('focus', onFocus); unsub() }
  }, [refresh])
  return { data, error, refresh, setData, slow }
}

// ---------- toast ----------

export type ToastState = { text: string; undo?: () => Promise<unknown> | void; where?: string } | null

export function useToast() {
  const [toast, setToast] = useState<ToastState>(null)
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const show = useCallback((t: ToastState) => {
    clearTimeout(timer.current)
    setToast(t)
    if (t) timer.current = setTimeout(() => setToast(null), 12_000)
  }, [])
  useEffect(() => () => clearTimeout(timer.current), [])
  return { toast, show }
}

export function Toast({ toast, onDone, where }: { toast: ToastState; onDone: () => void; where?: string }) {
  if (!toast || (where && toast.where !== where)) return null
  return (
    <div className="toast" role="status">
      <span>{toast.text}</span>
      {toast.undo && <button type="button" onClick={async () => { const u = toast.undo; onDone(); await u?.() }}>Undo</button>}
    </div>
  )
}
