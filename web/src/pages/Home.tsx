import { useEffect, useRef, useState } from 'react'
import { api, type Home as HomeData, type InboxItem } from '../api'
import { Problem, Ring, useData } from '../ui'

const targetColors = [
  { color: '#0071E3', track: '#E3EEFB' },
  { color: '#1D7A36', track: '#E2F2E6' },
  { color: '#C45100', track: '#FCEBDD' },
  { color: '#8E44AD', track: '#F1E6F6' },
]

export default function Home() {
  const { data: h, error, refresh } = useData(api.home)
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setActionError('')
    try {
      await fn()
      await refresh()
    } catch (e) {
      setActionError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  if (!h) return <div className="page"><Problem error={error} /></div>

  return (
    <div className="page">
      <header className="stack" style={{ gap: 6 }}>
        <p className="eyebrow">{h.date_label}</p>
        <h1 className="title">{h.greeting}</h1>
        <p className="lede">{h.summary}</p>
      </header>

      <div className="stack">
        <NextUp h={h} busy={busy} act={act} />
        <TellClaude initial={h.inbox} onChanged={refresh} />
        <Problem error={actionError || error} />
      </div>

      <div className="two-col">
        <section aria-labelledby="plan-h" className="stack" style={{ flex: '3 1 400px', minWidth: 0 }}>
          <div className="section-head">
            <h2 id="plan-h" className="section">Today</h2>
            {h.total > 0 && <span className="meta">{h.planned} planned</span>}
          </div>
          <div className="card list">
            {h.tasks.length === 0 ? (
              <div className="empty">
                <p>Nothing planned yet. Start from your weekly routine, then adjust with Claude.</p>
                <button className="pill primary" disabled={busy} onClick={() => act(api.planDay)}>Plan today from my routine</button>
              </div>
            ) : (
              h.tasks.map((t) => (
                <button key={t.id} type="button" className={'task' + (t.done ? ' done' : '')} aria-pressed={t.done}
                  disabled={busy} onClick={() => act(() => api.setDone(t.id, !t.done))}>
                  <span className={'check' + (t.done ? ' on' : '')}>
                    {t.done && (
                      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M5 12l5 5L20 7" /></svg>
                    )}
                  </span>
                  <span className="task-body">
                    <span className="task-text">
                      <span className="task-title">{t.title}</span>
                      <span className="meta">{t.area}</span>
                    </span>
                    {t.is_next && <span className="chip blue">Now</span>}
                    <span className="task-est">{t.est}</span>
                  </span>
                </button>
              ))
            )}
          </div>
        </section>

        <section aria-labelledby="week-h" className="stack" style={{ flex: '2 1 280px', minWidth: 0 }}>
          <div className="section-head">
            <h2 id="week-h" className="section">This week</h2>
            <span className="meta">Since Monday</span>
          </div>
          <div className="card list">
            {h.targets.map((t, i) => {
              const c = targetColors[i % targetColors.length]
              return (
                <div key={t.key} className="target">
                  <Ring pct={t.goal ? t.value / t.goal : 0} size={36} stroke={6} color={c.color} track={c.track} />
                  <span className="target-body">
                    <span className="target-label">{t.label}</span>
                    <span className="target-val">{fmt(t.value)}<span> / {fmt(t.goal)}</span></span>
                    <button type="button" className="target-add" aria-label={`Add 1 to ${t.label}`} disabled={busy}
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

const fmt = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1))

function NextUp({ h, busy, act }: { h: HomeData; busy: boolean; act: (fn: () => Promise<unknown>) => void }) {
  const next = h.next
  return (
    <section aria-labelledby="next-h" className="card next">
      <div className="next-body">
        <h2 id="next-h" className="next-label">Next up</h2>
        {next ? (
          <>
            <p className="next-title">{next.title}</p>
            <p className="next-meta">{[next.est, next.why || next.area].filter(Boolean).join(' · ')}</p>
            <div className="btn-row" style={{ marginTop: 12 }}>
              <button className="pill primary" disabled={busy} onClick={() => act(() => api.setDone(next.id, true))}>Mark done</button>
              <button className="pill secondary" disabled={busy} onClick={() => act(() => api.skip(next.id))}>Not now</button>
            </div>
          </>
        ) : h.total > 0 ? (
          <>
            <p className="next-title">All done for today.</p>
            <p className="next-meta">Rest is part of the plan.</p>
          </>
        ) : (
          <>
            <p className="next-title">No plan yet.</p>
            <p className="next-meta">Plan today from your routine below, or tell Claude what today looks like.</p>
          </>
        )}
      </div>
      <div className="ring-wrap" role="img" aria-label={`${h.done_count} of ${h.total} done today`}>
        <Ring pct={h.total ? h.done_count / h.total : 0} size={104} stroke={11} />
        <div className="ring-label">
          <strong>{h.done_count}/{h.total}</strong>
          <span>done</span>
        </div>
      </div>
    </section>
  )
}

function TellClaude({ initial, onChanged }: { initial: InboxItem | null; onChanged: () => Promise<void> }) {
  const [note, setNote] = useState('')
  const [item, setItem] = useState<InboxItem | null>(initial)
  const [picks, setPicks] = useState<boolean[]>([])
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const box = useRef<HTMLTextAreaElement>(null)

  // Keep checkboxes in step with the proposal; poll while Claude is thinking.
  useEffect(() => {
    if (item?.status === 'ready') setPicks((item.proposals ?? []).map(() => true))
    if (item?.status !== 'thinking') return
    const t = setInterval(async () => {
      try {
        const next = await api.inbox(item.id)
        if (next.status !== 'thinking') setItem(next)
      } catch { /* keep polling */ }
    }, 2500)
    return () => clearInterval(t)
  }, [item?.id, item?.status])

  const resize = () => {
    const el = box.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = Math.min(el.scrollHeight, 160) + 'px'
  }

  const send = async () => {
    const text = note.trim()
    if (!text || item?.status === 'thinking') return
    setErr('')
    try {
      const { id } = await api.send(text)
      setItem({ id, note: text, status: 'thinking', rationale: '', proposals: [], applied: [], error: '' })
      setNote('')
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

  return (
    <>
      <section aria-label="Tell Claude" className="stack" style={{ gap: 8 }}>
        <div className="card composer">
          <label htmlFor="tell" className="sr-only">Tell Claude what's going on</label>
          <textarea id="tell" ref={box} rows={1} value={note} placeholder="Plan doesn't fit today? Tell Claude what's going on…"
            onChange={(e) => { setNote(e.target.value); resize() }}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); send() } }} />
          <button type="button" className="send" aria-label="Send to Claude" disabled={!note.trim() || thinking} onClick={send}>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M12 19V5M5 12l7-7 7 7" /></svg>
          </button>
        </div>
        {thinking ? (
          <p role="status" className="hint status">Claude is reading your plan and pipeline… this can take up to a minute.</p>
        ) : (
          <p className="hint">Claude reads your plan, pipeline and memory, then suggests changes. Nothing changes until you apply. Enter to send.</p>
        )}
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
                <label key={i} className="proposal-item row-sep">
                  <input type="checkbox" checked={picks[i] ?? true} onChange={() => setPicks(picks.map((v, j) => (j === i ? !v : v)))} />
                  <span style={{ fontSize: 15 }}>{p.summary}</span>
                </label>
              ))}
            </div>
          ) : (
            <p className="meta" style={{ margin: 0 }}>No changes needed.</p>
          )}
          <div className="btn-row">
            {proposals.length > 0 && (
              <button className="pill primary" disabled={busy || chosen.length === 0}
                onClick={() => run(() => api.apply(item.id, chosen), (it) => ({ ...it, status: 'applied', applied: chosen }))}>
                Apply {chosen.length} {chosen.length === 1 ? 'change' : 'changes'}
              </button>
            )}
            <button className="pill secondary" disabled={busy} onClick={() => run(() => api.dismiss(item.id), () => null)}>
              {proposals.length > 0 ? 'Dismiss' : 'OK'}
            </button>
          </div>
        </section>
      )}

      {item?.status === 'applied' && (
        <section className="card proposal" aria-live="polite">
          <div className="btn-row" style={{ alignItems: 'center' }}>
            <span className="ok-text">Applied. Today and your pipeline are updated.</span>
            <button className="link-btn" disabled={busy} onClick={() => run(() => api.undo(item.id), () => null)}>Undo</button>
            <button className="link-btn" style={{ color: 'var(--muted)' }} onClick={() => setItem(null)}>Close</button>
          </div>
        </section>
      )}

      {item?.status === 'failed' && (
        <section className="card proposal" role="alert">
          <h2 className="section">Claude couldn't finish</h2>
          <p style={{ margin: 0, fontSize: 15, color: 'var(--ink-2)' }}>{item.error}</p>
          <div className="btn-row">
            <button className="pill secondary" disabled={busy} onClick={() => run(() => api.dismiss(item.id), () => null)}>Dismiss</button>
          </div>
        </section>
      )}
    </>
  )
}
