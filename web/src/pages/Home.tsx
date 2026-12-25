import { useCallback, useEffect, useRef, useState } from 'react'
import { api, type Ambient, type GoalGlance, type Home as HomeData, type InboxItem, type Step, type TargetPace } from '../api'
import { CopyButton, Link, Ring, SectionError, Skeleton, Toast, WarnIcon, fmtMin, useData, useOnline, useToast, type ToastState } from '../ui'

const targetColors = [
  { color: 'var(--accent)', track: 'var(--accent-track)' },
  { color: 'var(--good)', track: 'var(--good-tint)' },
  { color: 'var(--warn)', track: 'var(--warn-track)' },
  { color: 'var(--purple)', track: 'var(--purple-track)' },
]

const closeLabel: Record<string, string> = { rejected: 'Rejected', withdrew: 'Withdrew', no_reply: 'No reply' }

export default function Home() {
  const { data: h, error, refresh, slow } = useData(api.home)
  const amb = useData(api.ambient)
  const geo = useLiveLocation(amb.refresh)
  // Claude is picking a quote for this moment (a few seconds): check back shortly.
  const thoughtPending = !!amb.data?.thought_pending
  useEffect(() => {
    if (!thoughtPending) return
    const t = setTimeout(() => { amb.refresh() }, 5_000)
    return () => clearTimeout(t)
  }, [thoughtPending, amb.refresh])
  const [pick, setPick] = useState(0)
  const [showAll, setShowAll] = useState(false)
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')
  const { toast, show } = useToast()
  const online = useOnline()

  const setErrOf = (e: unknown) => setActionError((e as Error).message)
  const act = async (fn: () => Promise<unknown>, t?: ToastState) => {
    setBusy(true)
    setActionError('')
    try {
      await fn()
      show(t ? { ...t, undo: t.undo ? async () => { try { await t.undo!() } catch (e) { setErrOf(e) } await refresh() } : undefined } : null)
      await refresh()
    } catch (e) {
      setActionError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (!h) {
    if (error) return <div className="page"><SectionError what="today’s plan" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={3} />}</div>
  }
  const disabled = busy || !online
  // Pull a backlog step into today; Undo takes the task off again.
  const pull = async (st: Step) => {
    setBusy(true)
    setActionError('')
    try {
      const r = await api.pull(st.id)
      setPick(0)
      show({ where: 'home', text: `Added “${st.title}” to today.`, undo: async () => { try { await api.deleteTask(r.task_id) } catch (e) { setErrOf(e) } await refresh() } })
      await refresh()
    } catch (e) {
      setErrOf(e)
      await refresh()
    } finally {
      setBusy(false)
    }
  }
  // When the plan is done, Next up offers a backlog pick; the list below leaves it out.
  const planDone = h.total > 0 && !h.next
  const offered = planDone && h.backlog.length ? h.backlog[pick % h.backlog.length] : null
  const listed = h.backlog.filter((b) => b !== offered)
  const shown = showAll ? listed : listed.slice(0, 3)

  return (
    <div className="page">
      <header className="stack" style={{ gap: 20 }}>
        <div className="home-head">
          <div className="stack" style={{ gap: 6, flex: '999 1 420px', minWidth: 0 }}>
            <p className="eyebrow">{h.date_label}</p>
            <h1 className="title">{h.greeting}</h1>
            <p className="lede">{h.summary}</p>
          </div>
          {amb.data && <WeatherCard a={amb.data} geo={geo} />}
        </div>
        {amb.data && (
          <figure className="thought">
            <figcaption className="small-label">{amb.data.thought.label}</figcaption>
            <blockquote className="thought-text">“{amb.data.thought.text}”</blockquote>
            <span className="meta">{amb.data.thought.by}</span>
          </figure>
        )}
      </header>

      <div className="stack">
        <div className="next-row">
          <NextUp h={h} disabled={disabled} act={act} refresh={refresh} offered={offered} onPull={pull} onOther={() => setPick(pick + 1)} />
          <GoalsCard goals={h.goals} />
        </div>
        <Toast toast={toast} onDone={() => show(null)} where="home" />
        <TellClaude initial={h.inbox} onChanged={refresh} online={online} targets={h.targets} />
        {actionError && <p className="hint error" role="alert">{actionError}</p>}
      </div>

      <div className="two-col">
        <section aria-labelledby="plan-h" className="stack" style={{ flex: '3 1 400px' }}>
          <TodayHead h={h} disabled={disabled} act={act} />
          <div className="card list">
            {h.tasks.length === 0 ? (
              <div className="empty">
                <p>Nothing planned yet. Start from your weekly routine, then adjust with Claude.</p>
                <button className="pill primary" disabled={disabled} onClick={() => act(api.planDay)}>Plan today from my routine</button>
              </div>
            ) : (
              h.tasks.map((t) => (
                <button key={t.id} type="button" className={'task' + (t.done ? ' done' : '')} aria-pressed={t.done}
                  disabled={disabled} onClick={() => act(() => api.setDone(t.id, !t.done))}>
                  <span className={'check' + (t.done ? ' on' : '')}>
                    {t.done && <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M5 12l5 5L20 7" /></svg>}
                  </span>
                  <span className="task-body">
                    <span className="task-text">
                      <span className="task-title">{t.title}</span>
                      <span className="meta">{t.goal} · {t.moves}</span>
                    </span>
                    {t.source && !t.done && <span className="chip gray">From backlog</span>}
                    {t.is_next && <span className="chip blue">Now</span>}
                    <span className="task-est">{t.est}</span>
                  </span>
                </button>
              ))
            )}
          </div>
          {listed.length > 0 && (
            <>
              <div className="section-head" style={{ paddingTop: 12 }}>
                <h3 id="keep-h" className="section" style={{ fontSize: 17 }}>Keep going</h3>
                <span className="meta">{h.next ? 'If you finish early' : 'Your plan is done'} · {h.spare_min ? fmtMin(h.spare_min) + ' free' : 'no time left'}</span>
              </div>
              <div className="card list" role="list" aria-labelledby="keep-h">
                {shown.map((b) => (
                  <div key={b.id} role="listitem" className="step">
                    <span className="step-body">
                      <span className="task-text">
                        <span className="task-title">{b.title}</span>
                        <span className="meta">{b.goal} · {b.why}</span>
                      </span>
                      <span className="task-est">{b.est}</span>
                      <button type="button" className="pill secondary tiny" disabled={disabled} aria-label={`Add “${b.title}” to today`} onClick={() => pull(b)}>Add</button>
                    </span>
                  </div>
                ))}
                {listed.length > 3 && (
                  <button type="button" className="link-btn small" style={{ alignSelf: 'flex-start', margin: '2px 8px 4px' }} aria-expanded={showAll} onClick={() => setShowAll(!showAll)}>
                    {showAll ? 'Show fewer' : `Show all ${listed.length}`}
                  </button>
                )}
              </div>
              <p className="meta" style={{ margin: 0, padding: '0 4px', lineHeight: 1.5 }}>Ranked by how soon each moves a goal: due dates and live interviews first, then the offer before longer goals, then whatever is furthest behind this week. Short steps lead when little time is left.</p>
            </>
          )}
        </section>

        <section aria-labelledby="week-h" className="stack" style={{ flex: '2 1 340px' }}>
          <div className="section-head">
            <h2 id="week-h" className="section">This week</h2>
            <span className="meta">Tick: where today’s plan puts you</span>
          </div>
          <div className="card list">
            {h.targets.map((t, i) => {
              const c = targetColors[i % targetColors.length]
              const showTick = t.expected > 0 && t.value < t.goal
              return (
                <div key={t.key} className="target">
                  <span role="img" aria-label={`${fmt(t.value)} of ${fmt(t.goal)}${t.expected > 0 ? `, the plan says ${fmt(t.expected)} by today` : ''}`} style={{ display: 'flex' }}>
                    <Ring pct={t.goal ? t.value / t.goal : 0} size={40} stroke={6} color={c.color} track={c.track} tick={showTick ? t.expected / t.goal : null} />
                  </span>
                  <span className="target-body">
                    <span className="target-text">
                      <span className="target-label">{t.label}</span>
                      <span className={'target-pace ' + t.pace_tone}>{t.pace}</span>
                    </span>
                    <span className="target-val">{fmt(t.value)}<span> / {fmt(t.goal)}</span></span>
                    <button type="button" className="circle-btn" aria-label={`Add 1 to ${t.label}`} disabled={disabled}
                      onClick={() => act(() => api.logMetric(t.key, 1))}>+</button>
                  </span>
                </div>
              )
            })}
          </div>
        </section>
      </div>
    </div>
  )
}


function TodayHead({ h, disabled, act }: { h: HomeData; disabled: boolean; act: (fn: () => Promise<unknown>) => void }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <div className="section-head">
        <h2 id="plan-h" className="section">Today</h2>
        <span className={'fit' + (h.over ? ' over' : '')}>
          {h.fit_text}
          <button type="button" className="link-btn small" style={{ fontSize: 13 }} aria-expanded={open} onClick={() => setOpen(!open)}>Change</button>
        </span>
      </div>
      {open && (
        <div className="time-panel" role="group" aria-label="Time for tasks today">
          <span style={{ fontSize: 14, fontWeight: 600 }}>Time for tasks today</span>
          <span className="stepper">
            <button type="button" className="circle-btn" aria-label="30 minutes less" disabled={disabled || h.budget_min + h.adjust_min <= 0}
              onClick={() => act(() => api.dayTime({ adjust_min: h.adjust_min - 30 }))}>−</button>
            <output aria-live="polite">{fmtMin(Math.max(0, h.budget_min + h.adjust_min))}</output>
            <button type="button" className="circle-btn" aria-label="30 minutes more" disabled={disabled}
              onClick={() => act(() => api.dayTime({ adjust_min: h.adjust_min + 30 }))}>+</button>
          </span>
          <label style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 14, color: 'var(--ink-2)' }}>
            Stop by
            <input type="time" className="time-input" defaultValue={h.stop_by} disabled={disabled}
              onBlur={(e) => { if (e.target.value && e.target.value !== h.stop_by) act(() => api.dayTime({ stop_by: e.target.value })) }} />
          </label>
          <p>Starts from your weekly routine ({fmtMin(h.budget_min)} on {h.day_name}s; change it on Career). Later in the day North Star uses whichever is less: this, or the time until you stop.</p>
        </div>
      )}
    </>
  )
}

function NextUp({ h, disabled, act, refresh, offered, onPull, onOther }: {
  h: HomeData; disabled: boolean; act: (fn: () => Promise<unknown>, t?: ToastState) => void; refresh: () => Promise<void>
  offered: Step | null; onPull: (s: Step) => void; onOther: () => void
}) {
  const next = h.next
  const extra = h.tasks.filter((t) => t.source && t.done).length
  return (
    <section aria-labelledby="next-h" className="card next">
      <div className="next-body">
        <h2 id="next-h" className="small-label">{next ? (next.source ? 'Next up · from your backlog' : 'Next up') : offered ? 'Plan done · next from your backlog' : 'Next up'}</h2>
        {next ? (
          <>
            <p className="next-title">{next.title}</p>
            <p className="next-meta">{[next.est, next.topic ? `Today: ${next.topic}` : next.why || next.area].filter(Boolean).join(' · ')}</p>
            <p className="moves"><span className="chip blue">{next.goal}</span>{next.moves}</p>
            {h.next_too_long && <p className="warn-text" style={{ margin: 0, fontSize: 14 }}>Longer than the time you have left today.</p>}
            <div className="btn-row" style={{ marginTop: 12 }}>
              <button className="pill primary" disabled={disabled} onClick={() => act(() => api.setDone(next.id, true),
                { where: 'home', text: `Marked “${next.title}” done.`, undo: () => api.setDone(next.id, false).then(refresh) })}>Mark done</button>
              <button className="pill secondary" disabled={disabled} onClick={() => {
                const prev = h.tasks.find((t) => t.id === next.id)
                act(() => api.skip(next.id), {
                  where: 'home', text: `Moved “${next.title}” to the end of today.`,
                  undo: () => api.unskip(next.id, prev?.skipped_at ?? '').then(refresh),
                })
              }}>Not now</button>
              {next.ask && <CopyButton key={next.id} text={next.ask} label="Copy prompt for Claude" copied="Copied. Paste it to Claude" className="pill secondary" />}
            </div>
          </>
        ) : offered ? (
          <>
            <p className="next-title">{offered.title}</p>
            <p className="next-meta">{offered.est} · {offered.why}</p>
            <p className="moves"><span className="chip blue">{offered.goal}</span>{offered.moves}</p>
            <div className="btn-row" style={{ marginTop: 12 }}>
              <button className="pill primary" disabled={disabled} onClick={() => onPull(offered)}>Add to today</button>
              {h.backlog.length > 1 && <button className="pill secondary" disabled={disabled} onClick={onOther}>Something else</button>}
            </div>
          </>
        ) : h.total > 0 ? (
          <>
            <p className="next-title">Your plan and backlog are done.</p>
            <p className="next-meta">Add a project or a goal to keep going.</p>
          </>
        ) : (
          <>
            <p className="next-title">No plan yet.</p>
            <p className="next-meta">Plan today from your routine below, or tell Claude what today looks like.</p>
          </>
        )}
      </div>
      <div className="ring-wrap" role="img" aria-label={`${h.done_count} of ${h.total} done today${extra ? `, ${extra} from the backlog` : ''}`}>
        <Ring pct={h.total ? h.done_count / h.total : 0} size={104} stroke={11} />
        <div className="ring-label"><strong>{h.done_count}/{h.total}</strong><span>{extra ? `+${extra} extra` : 'done'}</span></div>
      </div>
    </section>
  )
}

const WX: Record<string, string> = {
  sun: 'M12 7.5a4.5 4.5 0 1 1 0 9 4.5 4.5 0 0 1 0-9zM12 2.5v2M12 19.5v2M4.6 4.6l1.4 1.4M18 18l1.4 1.4M2.5 12h2M19.5 12h2M4.6 19.4L6 18M18 6l1.4-1.4',
  moon: 'M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z',
  rain: 'M7 16a4.5 4.5 0 0 1-.4-9 6 6 0 0 1 11.4 1.6A3.7 3.7 0 0 1 17.5 16zM9 19l-1 2M13 19l-1 2M17 19l-1 2',
  cloud: 'M7 18a4.5 4.5 0 0 1-.4-9 6 6 0 0 1 11.4 1.6A3.7 3.7 0 0 1 17.5 18z',
}

// Live location: once you allow it, every visit (and every 15 minutes while Home is open)
// sends your position, rounded to about 1 km, so the weather follows where you are.
type Geo = { state: 'unknown' | 'prompt' | 'granted' | 'denied' | 'unsupported'; locate: () => void; error: string }
function useLiveLocation(onUpdate: () => Promise<void>): Geo {
  const [state, setState] = useState<Geo['state']>('unknown')
  const [error, setError] = useState('')
  const locate = useCallback(() => {
    if (!navigator.geolocation) { setState('unsupported'); return }
    navigator.geolocation.getCurrentPosition(
      async (pos) => {
        setState('granted')
        setError('')
        try { await api.setLocation(pos.coords.latitude, pos.coords.longitude) } catch (e) { setError((e as Error).message) }
        await onUpdate()
      },
      (err) => {
        if (err.code === err.PERMISSION_DENIED) setState('denied')
        else setError('Couldn’t get your location just now; showing the last known place.')
      },
      { maximumAge: 10 * 60_000, timeout: 15_000 })
  }, [onUpdate])
  useEffect(() => {
    let timer: ReturnType<typeof setInterval> | undefined
    let status: PermissionStatus | undefined
    const start = (st: PermissionState) => {
      setState(st)
      clearInterval(timer)
      if (st === 'granted') {
        locate()
        timer = setInterval(locate, 15 * 60_000)
      }
    }
    if (!navigator.geolocation) { setState('unsupported'); return }
    if (navigator.permissions?.query) {
      navigator.permissions.query({ name: 'geolocation' }).then((p) => {
        status = p
        start(p.state)
        p.onchange = () => start(p.state)
      }).catch(() => setState('prompt'))
    } else {
      setState('prompt')
    }
    // The temperature refreshes with the forecast every 15 minutes even without a move.
    const tick = setInterval(() => { onUpdate() }, 15 * 60_000)
    return () => { clearInterval(timer); clearInterval(tick); if (status) status.onchange = null }
  }, [locate, onUpdate])
  return { state, locate, error }
}

// Weather: one tip for the day, for where you are.
function WeatherCard({ a, geo }: { a: Ambient; geo: Geo }) {
  const ask = geo.state === 'prompt' && (
    <button type="button" className="link-btn small" style={{ alignSelf: 'flex-start', padding: 0, minHeight: 32 }} onClick={geo.locate}>Use my live location</button>
  )
  const note = geo.state === 'denied' ? 'Location is blocked for this page, so this is the last known place. Allow it in Chrome’s site settings to follow you.'
    : geo.error
  if (a.weather) {
    const w = a.weather
    return (
      <section aria-label="Weather" className="card wx">
        <div className="wx-top">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke={w.icon === 'sun' ? 'var(--warn)' : 'var(--accent)'} strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={WX[w.icon]} /></svg>
          <div className="stack" style={{ gap: 2, minWidth: 0 }}>
            <span className="wx-temp">{Math.round(w.temp)}°</span>
            <span className="meta">{w.city}{geo.state === 'granted' ? ' · live' : ''} · {w.sky}</span>
            <span className="meta">H {Math.round(w.hi)}° · L {Math.round(w.lo)}°</span>
          </div>
        </div>
        <p className="wx-tip">{w.tip}</p>
        {ask}
        {note && <p className="meta" style={{ margin: 0, lineHeight: 1.45 }}>{note}</p>}
      </section>
    )
  }
  if (geo.state === 'granted' || geo.state === 'unknown') return null
  return (
    <section aria-label="Weather" className="card wx">
      <p className="wx-tip" style={{ margin: 0 }}>Weather and a tip for the day, for where you are. Your location is rounded to about 1 km.</p>
      {geo.state === 'prompt' && <button type="button" className="pill secondary small" style={{ alignSelf: 'flex-start' }} onClick={geo.locate}>Use my live location</button>}
      {note && <p className="meta" style={{ margin: 0 }}>{note}</p>}
    </section>
  )
}

// How far you are: one row per goal, recomputed on every load.
function GoalsCard({ goals }: { goals: GoalGlance[] }) {
  const tone: Record<string, string> = { on: 'var(--accent)', done: 'var(--good)', proof: 'var(--warn)', learning: 'var(--accent)', off: 'var(--fill-strong)', planned: 'var(--fill-strong)' }
  return (
    <section aria-labelledby="goals-h" className="card goals-card">
      <div className="section-head" style={{ padding: 0 }}>
        <h2 id="goals-h" className="small-label">How far you are</h2>
        <Link href="/career" style={{ fontSize: 13, fontWeight: 500, textDecoration: 'none' }}>All goals</Link>
      </div>
      {goals.map((g) => (
        <Link key={g.key} href={g.href} className="goal-row">
          <span className="goal-row-head"><strong>{g.title}</strong><span className="meta">{g.when}</span></span>
          <span className="segs" role="img" aria-label={g.measure}>{g.segs.map((sg, i) => <i key={i} style={{ background: tone[sg] ?? 'var(--fill-strong)' }} />)}</span>
          <span className="goal-measure">{g.measure}</span>
        </Link>
      ))}
    </section>
  )
}

const fmt = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1))

const steps = ['Reading your plan', 'Reading your pipeline', 'Writing suggestions']

type FailCopy = { title: string; body: string; cmd?: string; action: 'again' | 'queue'; log?: boolean }

function failCopy(it: InboxItem, resetLabel: string): FailCopy {
  switch (it.error_kind) {
    case 'not_installed':
      // Not finding claude also happens when it is installed somewhere North Star's PATH doesn't reach.
      return { title: 'North Star can’t find Claude Code', body: 'North Star sends your note through the claude command and couldn’t find it. If Claude Code isn’t installed, install it in Terminal and sign in once. If it is, run make agent in the north-star folder (or restart North Star from a Terminal where claude works) so it can find it. Then send again; your note is still in the box.', cmd: 'curl -fsSL https://claude.ai/install.sh | bash', action: 'again' }
    case 'logged_out':
      return { title: 'Claude Code isn’t signed in', body: 'Run this in Terminal and sign in with your Claude account, then send again. Your note is still in the box.', cmd: 'claude', action: 'again' }
    case 'limit':
      return { title: 'You’ve reached your Claude limit for now', body: `It resets${resetLabel ? ' at ' + resetLabel : ' soon'}. Your note is saved, and North Star can send it as soon as the limit resets.`, action: 'queue' }
    case 'timeout':
      return { title: 'Claude didn’t finish within 2 minutes', body: 'Nothing was changed. Claude Code may be busy or offline. Your note is still in the box.', action: 'again', log: true }
  }
  return { title: 'Claude couldn’t finish', body: `${it.error ? 'Claude Code stopped with: “' + it.error + '” ' : ''}Nothing was changed, and your note is still in the box.`, action: 'again', log: true }
}

function TellClaude({ initial, onChanged, online, targets }: { initial: InboxItem | null; onChanged: () => Promise<void>; online: boolean; targets: TargetPace[] }) {
  const [note, setNote] = useState(initial && ['failed', 'queued'].includes(initial.status) ? initial.note : '')
  const [item, setItem] = useState<InboxItem | null>(initial)
  const [picks, setPicks] = useState<boolean[]>([])
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [cancelled, setCancelled] = useState(false)
  const [elapsed, setElapsed] = useState(0)
  const [recentOpen, setRecentOpen] = useState(false)
  const [recent, setRecent] = useState<InboxItem[]>([])
  const [toastState, setToast] = useState<ToastState>(null)
  const [resetLabel, setResetLabel] = useState('')
  const box = useRef<HTMLTextAreaElement>(null)
  const startedRef = useRef<{ id: number; at: number }>({ id: 0, at: 0 })

  const loadRecent = () => api.recent().then(setRecent).catch(() => {})
  useEffect(() => { if (recentOpen) loadRecent() }, [recentOpen, item?.status])

  // Poll while Claude is working; keep checkboxes in step with the proposal.
  useEffect(() => {
    if (item?.status === 'ready') setPicks((item.proposals ?? []).map(() => true))
    if (item?.status === 'failed' && item.error_kind === 'limit') api.limits().then((p) => setResetLabel(p.week && p.pct >= 95 ? p.week_reset : p.session_reset)).catch(() => {})
    if (item?.status !== 'thinking') return
    // Count from when this note started, not from the latest step change.
    if (startedRef.current.id !== item.id) startedRef.current = { id: item.id, at: item.created_at ? Date.parse(item.created_at) : Date.now() }
    const started = startedRef.current.at
    setElapsed(Math.max(0, Math.floor((Date.now() - started) / 1000)))
    const tick = setInterval(() => setElapsed(Math.max(0, Math.floor((Date.now() - started) / 1000))), 1000)
    const poll = setInterval(async () => {
      try {
        const next = await api.inbox(item.id)
        if (next.status !== 'thinking' || next.step !== item.step) setItem(next)
        if (next.status === 'failed') setNote((n) => n || next.note)
      } catch { /* keep polling */ }
    }, 1500)
    return () => { clearInterval(tick); clearInterval(poll) }
  }, [item?.id, item?.status, item?.step])

  const resize = () => {
    const el = box.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = Math.min(el.scrollHeight, 160) + 'px'
  }

  const send = async (override?: string) => {
    const text = (override ?? note).trim()
    if (!text || item?.status === 'thinking') return
    setErr('')
    setCancelled(false)
    try {
      const { id } = await api.send(text)
      setItem({ id, note: text, status: 'thinking', rationale: '', proposals: [], applied: [], error: '', error_kind: '', step: 0, send_at: '', can_undo: false, changed: 0, created_at: '' })
      setNote(text)
      requestAnimationFrame(resize)
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const run = async (fn: () => Promise<unknown>, after: (it: InboxItem) => InboxItem | null) => {
    if (!item) return
    setBusy(true)
    setErr('')
    try {
      await fn()
      setItem(after(item))
      await onChanged()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const proposals = item?.proposals ?? []
  const chosen = picks.map((p, i) => (p ? i : -1)).filter((i) => i >= 0)
  const thinking = item?.status === 'thinking'
  const failed = item?.status === 'failed'
  const fc = failed && item ? failCopy(item, resetLabel) : null
  const hint = cancelled ? 'Cancelled. Nothing was changed, and your note is still in the box.'
    : 'Claude reads your plan, pipeline and memory, then suggests changes. Nothing changes until you apply. Enter to send.'

  return (
    <>
      <section aria-label="Tell Claude" className="stack" style={{ gap: 8 }}>
        <div className="card composer">
          <label htmlFor="tell" className="sr-only">Tell Claude what's going on</label>
          <textarea id="tell" ref={box} rows={1} value={note} placeholder="Plan doesn't fit today? Tell Claude what's going on…"
            onChange={(e) => { setNote(e.target.value); resize() }}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send() } }} />
          <button type="button" className="send" aria-label="Send to Claude" disabled={!note.trim() || thinking || !online} onClick={() => send()}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 19V5M5 12l7-7 7 7" /></svg>
          </button>
        </div>

        {thinking && item && (
          <div className="progress" role="status" aria-live="polite">
            <ol aria-label="Claude's progress">
              {steps.map((label, i) => {
                const done = i < item.step, now = i === Math.min(item.step, 2) && !done
                return (
                  <li key={label} aria-current={now ? 'step' : undefined}>
                    {done ? (
                      <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="8" fill="var(--good)" /><path d="M4.6 8.2l2.2 2.2 4.6-4.8" fill="none" stroke="var(--card)" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" /></svg>
                    ) : now ? (
                      <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.5" fill="none" stroke="var(--fill-strong)" strokeWidth="3" /><path className="spin" d="M8 1.5a6.5 6.5 0 0 1 6.5 6.5" fill="none" stroke="var(--accent)" strokeWidth="3" strokeLinecap="round" /></svg>
                    ) : (
                      <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.5" fill="none" stroke="var(--unchecked)" strokeWidth="1.5" /></svg>
                    )}
                    <span>{label}</span>
                  </li>
                )
              })}
            </ol>
            <span className="elapsed">{elapsed} s · usually under a minute</span>
            <button type="button" className="pill secondary tiny" disabled={busy} onClick={() => run(() => api.cancel(item.id), () => { setCancelled(true); return null })}>Cancel</button>
          </div>
        )}

        {fc && item && (
          <div className="failure" role="alert">
            <WarnIcon />
            <div className="failure-body">
              <p className="title2">{fc.title}</p>
              <p>{fc.body}</p>
              {fc.cmd && <div className="cmd-row"><code className="cmd">{fc.cmd}</code><CopyButton text={fc.cmd} /></div>}
              <div className="btn-row" style={{ marginTop: 8 }}>
                {fc.action === 'queue' ? (
                  <>
                    <button type="button" className="pill primary small" disabled={busy || !online} onClick={async () => {
                      try {
                        const q = await api.queue(item.id)
                        const it = item
                        setItem({ ...it, status: 'queued', send_at: q.send_at })
                        setToast({ text: `Your note will send at ${q.label}, when the limit resets.`, undo: async () => { await api.unqueue(it.id); setItem({ ...it, status: 'failed' }) } })
                      } catch (e) { setErr((e as Error).message) }
                    }}>Send {resetLabel ? 'at ' + resetLabel : 'when it resets'}</button>
                    <Link href="/usage" className="pill secondary small">See usage</Link>
                  </>
                ) : (
                  <button type="button" className="pill primary small" disabled={busy || !online} onClick={() => send()}>Send again</button>
                )}
                {fc.log && <span className="meta">Details are in ~/.north-star/server.log</span>}
              </div>
            </div>
          </div>
        )}

        {item?.status === 'queued' && (
          <>
            <Toast toast={toastState} onDone={() => setToast(null)} />
            {!toastState && <p className="hint" role="status">Waiting for the limit to reset. It sends at {new Date(item.send_at).toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })} by itself.</p>}
          </>
        )}

        <div className="hint-row">
          <p>{!thinking && !failed && item?.status !== 'queued' ? hint : ''}</p>
          <button type="button" className="link-btn small" style={{ fontSize: 13 }} aria-expanded={recentOpen} onClick={() => setRecentOpen(!recentOpen)}>{recentOpen ? 'Hide recent' : 'Recent'}</button>
        </div>
        {recentOpen && <Recent items={recent} current={item} onUndo={async (id) => { await api.undo(id); await loadRecent(); await onChanged() }} onRetry={(n) => { setRecentOpen(false); send(n) }} />}
        {err && <p role="alert" className="hint error">{err}</p>}
      </section>

      {item?.status === 'ready' && (
        <section aria-labelledby="prop-h" className="card proposal">
          <div className="stack" style={{ gap: 4 }}>
            <h2 id="prop-h" className="section">Claude suggests</h2>
            <p style={{ margin: 0, fontSize: 15, lineHeight: 1.5, color: 'var(--ink-2)' }}>{item.rationale}</p>
          </div>
          {proposals.length > 0 ? (
            <div className="proposal-list">
              {proposals.map((p, i) => (
                <label key={i} className="proposal-item">
                  <input type="checkbox" checked={picks[i] ?? true} onChange={() => setPicks(picks.map((v, j) => (j === i ? !v : v)))} />
                  <span className="proposal-text">
                    <span style={{ fontSize: 15 }}>{p.summary}</span>
                    {p.type === 'close_application' && <span className="meta">Closes as {closeLabel[p.reason ?? ''] ?? p.reason}{p.note ? ` · Adds a note: ${p.note}` : ''}</span>}
                    {p.type === 'rate_question' && p.gap && <span className="meta">To work on: {p.gap}</span>}
                    {p.type === 'add_task' && p.metric_key && (
                      <span className="meta">Counts toward {targets.find((t) => t.key === p.metric_key)?.label ?? p.metric_key} +{fmt(p.metric_amount || 1)} when ticked</span>
                    )}
                  </span>
                </label>
              ))}
            </div>
          ) : (
            <p className="meta" style={{ margin: 0 }}>No changes needed.</p>
          )}
          <div className="btn-row">
            {proposals.length > 0 && (
              <button className="pill primary" disabled={busy || chosen.length === 0 || !online}
                onClick={() => run(() => api.apply(item.id, chosen), (it) => { setNote(''); return { ...it, status: 'applied', applied: chosen } })}>
                Apply {chosen.length} {chosen.length === 1 ? 'change' : 'changes'}
              </button>
            )}
            <button className="pill secondary" disabled={busy || !online} onClick={() => run(() => api.dismiss(item.id), () => { setNote(''); return null })}>
              {proposals.length > 0 ? 'Dismiss' : 'OK'}
            </button>
          </div>
        </section>
      )}

      {item?.status === 'applied' && (
        <section className="card proposal" aria-live="polite">
          <div className="btn-row">
            <span className="ok-text">Applied. Today and your pipeline are updated.</span>
            <button className="link-btn" disabled={busy || !online} onClick={() => run(() => api.undo(item.id), () => null)}>Undo</button>
            <button className="link-btn" style={{ color: 'var(--muted)' }} onClick={() => setItem(null)}>Close</button>
          </div>
        </section>
      )}
    </>
  )
}

function when(iso: string) {
  if (!iso) return 'Just now'
  const d = new Date(iso)
  const now = new Date()
  const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' })
  const days = Math.floor((new Date(now.toDateString()).getTime() - new Date(d.toDateString()).getTime()) / 86_400_000)
  if (days === 0) return (now.getTime() - d.getTime() < 60_000 ? 'Just now' : 'Today, ' + time)
  if (days === 1) return 'Yesterday, ' + time
  if (days < 7) return d.toLocaleDateString('en-US', { weekday: 'short' }) + ', ' + time
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
}

const failLabel: Record<string, string> = { not_installed: 'Claude Code not found', logged_out: 'not signed in', limit: 'usage limit', timeout: 'timed out', other: 'Claude Code error' }

function Recent({ items, current, onUndo, onRetry }: { items: InboxItem[]; current: InboxItem | null; onUndo: (id: number) => Promise<void>; onRetry: (note: string) => void }) {
  const [busy, setBusy] = useState(false)
  return (
    <div className="recent" role="region" aria-label="Recent notes to Claude">
      {items.length === 0 && <p className="recent-foot">No notes yet.</p>}
      {items.map((it) => {
        const shown = current && current.id === it.id && ['ready', 'applied'].includes(current.status)
        let status: [string, string]
        switch (it.status) {
          case 'thinking': status = ['Thinking…', 'var(--accent-text)']; break
          case 'ready': status = ['Ready: suggestions shown above', 'var(--accent-text)']; break
          case 'applied': status = [`Applied ${it.changed} ${it.changed === 1 ? 'change' : 'changes'}${shown ? ', shown above' : it.can_undo ? '' : ', since changed again'}`, 'var(--good)']; break
          case 'failed': status = ['Failed: ' + (failLabel[it.error_kind] ?? 'error'), 'var(--warn-text)']; break
          case 'queued': status = ['Waiting for the limit to reset', 'var(--warn-text)']; break
          case 'undone': status = ['Undone', 'var(--muted)']; break
          case 'cancelled': status = ['Cancelled', 'var(--muted)']; break
          default: status = ['Dismissed', 'var(--muted)']
        }
        return (
          <div key={it.id} className="recent-row">
            <span>
              <span className="note">{it.note}</span>
              <span className="when">{when(it.created_at)} · <span style={{ fontWeight: 600, color: status[1] }}>{status[0]}</span></span>
            </span>
            {it.status === 'applied' && it.can_undo && !shown && (
              <button type="button" className="link-btn small" disabled={busy} onClick={async () => { setBusy(true); try { await onUndo(it.id) } finally { setBusy(false) } }}>Undo</button>
            )}
            {(it.status === 'failed' || it.status === 'cancelled') && <button type="button" className="link-btn small" onClick={() => onRetry(it.note)}>Send again</button>}
          </div>
        )
      })}
      <p className="recent-foot">Your last 5 notes. Undo works until something newer changes the same items.</p>
    </div>
  )
}
