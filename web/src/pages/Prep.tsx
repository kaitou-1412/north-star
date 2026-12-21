import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, type Blank, type Block, type Content, type Entry, type Prep as PrepData, type Seg } from '../api'
import { Chevron, SectionError, Skeleton, Toast, useData, useMediaQuery, useOnline, useToast } from '../ui'

type Unit = {
  id: string
  kind: Entry['kind'] | 'sub'
  title: string
  tag: string
  secId: string
  secTitle: string
  idx: number // position of the entry in its section (1-based, intro not counted)
  of: number
  entry: Entry
  sub?: number // index inside a deep-dive
  content: Content
}

const RATINGS = [
  { id: 'again', label: 'Again', when: 'tomorrow', days: 1 },
  { id: 'shaky', label: 'Shaky', when: 'in 3 days', days: 3 },
  { id: 'got', label: 'Got it', when: 'in 10 days', days: 10 },
] as const
const ratingName: Record<string, string> = { again: 'Needs another go', shaky: 'Shaky', got: 'Confident' }

const pref = {
  get: (k: string, d: boolean) => { const v = localStorage.getItem('north-star.prep.' + k); return v === null ? d : v === '1' },
  set: (k: string, v: boolean) => localStorage.setItem('north-star.prep.' + k, v ? '1' : '0'),
}

function buildUnits(p: PrepData): Unit[] {
  const out: Unit[] = []
  for (const s of p.doc.sections) {
    const counted = s.entries.filter((e) => e.kind !== 'intro')
    for (const e of s.entries) {
      const idx = counted.indexOf(e) + 1
      if (e.kind === 'topic') {
        (e.questions ?? []).forEach((q, i) => out.push({ id: q.id, kind: 'sub', title: q.title, tag: q.tag, secId: s.id, secTitle: s.title, idx, of: counted.length, entry: e, sub: i, content: q }))
      } else {
        out.push({ id: e.id, kind: e.kind, title: e.title, tag: e.tag, secId: s.id, secTitle: s.title, idx, of: counted.length, entry: e, content: e })
      }
    }
  }
  return out
}

const rateable = (u: Unit) => u.kind === 'q' || u.kind === 'sub'

export default function Prep() {
  const { data: p, error, refresh, slow } = useData(api.prep)
  if (!p) {
    if (error) return <div className="page wide"><SectionError what="your prep file" error={error} retry={refresh} /></div>
    return <div className="page wide">{slow && <Skeleton blocks={2} />}</div>
  }
  if (p.error) {
    return (
      <div className="page wide">
        <h1 className="title">Interview prep</h1>
        <div className="card section-error" role="alert">
          <p className="title2">{p.error.startsWith('no prep file') ? 'No prep file yet' : 'Couldn’t read your prep file'}</p>
          <p>{p.error}</p>
          <div className="btn-row" style={{ marginTop: 8 }}><button className="pill primary small" onClick={refresh}>Try again</button></div>
        </div>
      </div>
    )
  }
  return <PrepPage p={p} refresh={refresh} />
}

function PrepPage({ p, refresh }: { p: PrepData; refresh: () => Promise<void> }) {
  const units = useMemo(() => buildUnits(p), [p])
  const online = useOnline()
  const dueUnits = useMemo(() => units.filter((u) => p.reviews[u.id]?.due).sort((a, b) => p.reviews[a.id].due_on.localeCompare(p.reviews[b.id].due_on)), [units, p])
  const [active, setActive] = useState(() => {
    const saved = localStorage.getItem('north-star.prep.active')
    return units.find((u) => u.id === saved)?.id ?? dueUnits[0]?.id ?? units.find((u) => rateable(u) && !p.reviews[u.id])?.id ?? units[0]?.id
  })
  const cur = units.find((u) => u.id === active) ?? units[0]
  const [openSec, setOpenSec] = useState(cur?.secId ?? '')
  const [query, setQuery] = useState('')
  const [filter, setFilter] = useState<'all' | 'due' | 'fill'>('all')
  // Answers that still hold a **[…]** blank: your facts are missing. Resume deep-dives first.
  const blanks = useMemo(() => new Map((p.blanks ?? []).map((b) => [b.id, b])), [p])
  const fillUnits = useMemo(() => units.filter((u) => blanks.has(u.id)).sort((a, b) => Number(!a.secTitle.startsWith('Resume')) - Number(!b.secTitle.startsWith('Resume'))), [units, blanks])
  const [todayIds, setTodayIds] = useState<Record<string, boolean>>({})
  const [indexPref, setIndexPref] = useState(() => pref.get('contents', true))
  // The index stacks above the reader when the content is under 804 px
  // (index 300 + gap 24 + reader 480), i.e. a window under 932 px with the
  // 64 px margins. There it works like a menu: closed by default so the
  // question comes first, closed again after picking one, and not remembered.
  const stacked = useMediaQuery('(max-width: 931px)')
  const [stackedOpen, setStackedOpen] = useState(false)
  const indexOpen = stacked ? stackedOpen : indexPref
  const toggleIndex = () => {
    if (stacked) setStackedOpen(!stackedOpen)
    else { setIndexPref(!indexPref); pref.set('contents', !indexPref) }
  }
  const [recall, setRecall] = useState(() => pref.get('recall', true))
  const [autoNext, setAutoNext] = useState(() => pref.get('autonext', true))
  const [revealed, setRevealed] = useState<Record<string, boolean>>({})
  const [palette, setPalette] = useState(false)
  const [err, setErr] = useState('')
  const { toast, show } = useToast()

  useEffect(() => { if (cur) localStorage.setItem('north-star.prep.active', cur.id) }, [cur])
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); setPalette(true) }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  if (!cur) return <div className="page wide"><h1 className="title">Interview prep</h1><p className="lede">Your prep file has no questions yet.</p></div>

  const go = (id: string) => {
    const u = units.find((x) => x.id === id)
    if (!u) return
    setActive(id)
    setOpenSec(u.secId)
    setPalette(false)
    setStackedOpen(false)
    // Start the next question at its top, not wherever the last one was scrolled to.
    const reader = document.querySelector('.reader')
    if (reader && reader.getBoundingClientRect().top < 0) window.scrollTo({ top: window.scrollY + reader.getBoundingClientRect().top - 16 })
  }
  const nextId = (from: string) => {
    if (filter === 'due') {
      const d = dueUnits.filter((u) => u.id !== from)
      return d[0]?.id ?? from
    }
    const i = units.findIndex((u) => u.id === from)
    return units[(i + 1) % units.length].id
  }
  const rate = async (rating: string) => {
    if (!online) return
    setErr('')
    const prevReview = p.reviews[cur.id]
    try {
      const r = await api.review(cur.id, rating)
      const back = rating === 'again' ? 'tomorrow' : 'on ' + new Date(r.due_on + 'T00:00:00').toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
      const label = RATINGS.find((x) => x.id === rating)!.label
      const from = cur.id
      if (autoNext) go(nextId(from))
      show({
        text: `Rated “${cur.title}” ${label}, back ${back}.`,
        undo: async () => { await api.unreview(r.id); go(from); await refresh() },
      })
      void prevReview
      await refresh()
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const q = query.trim().toLowerCase()
  const results = q ? units.filter((u) => (u.title + ' ' + u.secTitle + ' ' + (u.kind === 'sub' ? u.entry.title : '')).toLowerCase().includes(q)) : []
  const review = p.reviews[cur.id]
  const isRateable = rateable(cur)
  const shown = !isRateable || !recall || revealed[cur.id]
  const crumb = cur.kind === 'sub' ? `${cur.secTitle} · ${cur.entry.title} · question ${(cur.sub ?? 0) + 1} of ${cur.entry.questions?.length}` : cur.kind === 'intro' ? cur.secTitle : `${cur.secTitle} · ${cur.idx} of ${cur.of}`
  const statusText = !isRateable ? (cur.kind === 'practice' ? `${Object.keys(p.practice[cur.id] ?? {}).length} of ${cur.entry.practice?.length ?? 0} coded` : 'Note')
    : review ? `${ratingName[review.rating]} · ${review.due ? 'due today' : 'back on ' + new Date(review.due_on + 'T00:00:00').toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })}` : 'Not practised yet'

  return (
    <div className="page wide">
      <header className="prep-head">
        <div className="stack" style={{ gap: 6 }}>
          <h1 className="title">Interview prep</h1>
          <p className="lede" style={{ margin: 0 }}>{p.rateable} questions from your prep file · {p.due_count} due today · {p.confident} confident</p>
        </div>
        <div className="prep-tools">
          <button type="button" className="tool-btn search" onClick={() => setPalette(true)}>
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
            <span style={{ flex: 1, textAlign: 'left' }}>Jump to a question</span><span className="kbd">⌘K</span>
          </button>
          <button type="button" className="tool-btn" aria-pressed={stacked ? undefined : indexOpen} aria-expanded={stacked ? indexOpen : undefined} onClick={toggleIndex}>
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01" /></svg>
            Contents
          </button>
          <button type="button" className="tool-btn" role="switch" aria-checked={recall} onClick={() => { setRecall(!recall); pref.set('recall', !recall) }}>
            <span className={'switch' + (recall ? ' on' : '')}><span /></span>Recall first
          </button>
        </div>
      </header>

      <div className="prep-layout">
        {indexOpen && (
          <nav aria-label="Questions" className="card qindex">
            <div className="qindex-top">
              <label htmlFor="q-search" className="sr-only">Search questions</label>
              <div className="searchbox">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
                <input id="q-search" type="search" value={query} onChange={(e) => setQuery(e.target.value)} placeholder={`Search ${p.rateable} questions`} />
              </div>
              <div className="segmented full" role="group" aria-label="Show">
                <button type="button" aria-pressed={filter === 'all'} onClick={() => setFilter('all')}>All</button>
                <button type="button" aria-pressed={filter === 'due'} onClick={() => setFilter('due')}>Due · {dueUnits.length}</button>
                <button type="button" aria-pressed={filter === 'fill'} onClick={() => setFilter('fill')}>Fill in · {fillUnits.length}</button>
              </div>
            </div>
            <div className="qlist">
              {q ? (
                <>
                  <p className="meta" style={{ margin: 0, padding: '8px 16px 6px' }}>{results.length} {results.length === 1 ? 'result' : 'results'}</p>
                  <div className="qitems">{results.map((u) => <UnitRow key={u.id} u={u} p={p} cur={cur} go={go} flat />)}</div>
                  {results.length === 0 && <p className="meta" style={{ padding: 16, margin: 0, fontSize: 14 }}>No questions match “{query}”.</p>}
                </>
              ) : filter === 'fill' ? (
                <>
                  <p className="meta" style={{ margin: 0, padding: '8px 16px 6px' }}>{fillUnits.length ? 'Resume deep-dives first: interviewers dig into these' : 'Every answer has your facts'}</p>
                  <div className="qitems">{fillUnits.map((u) => <UnitRow key={u.id} u={u} p={p} cur={cur} go={go} flat />)}</div>
                </>
              ) : filter === 'due' ? (
                <>
                  <p className="meta" style={{ margin: 0, padding: '8px 16px 6px' }}>{dueUnits.length ? `${dueUnits.length} due, oldest first` : 'All caught up'}</p>
                  <div className="qitems">{dueUnits.map((u) => <UnitRow key={u.id} u={u} p={p} cur={cur} go={go} flat showDue />)}</div>
                  {dueUnits.length === 0 && <p className="meta" style={{ padding: '8px 16px 16px', margin: 0, fontSize: 14, lineHeight: 1.5 }}>Nothing due. Everything you’ve rated comes back later; switch to All to practise something new.</p>}
                </>
              ) : (
                p.doc.sections.map((s) => {
                  const ids = units.filter((u) => u.secId === s.id && rateable(u))
                  const got = ids.filter((u) => p.reviews[u.id]?.rating === 'got').length
                  const open = openSec === s.id
                  return (
                    <div key={s.id} className="stack" style={{ gap: 0 }}>
                      <button type="button" className="qsec" aria-expanded={open} onClick={() => setOpenSec(open ? '' : s.id)}>
                        <Chevron rotate={open ? 90 : 0} /><strong>{s.title}</strong><span className="meta">{ids.length ? `${got} / ${ids.length}` : ''}</span>
                      </button>
                      {open && (
                        <div className="qitems">
                          {s.entries.map((e) => e.kind === 'topic' ? <TopicRow key={e.id} e={e} p={p} cur={cur} units={units} go={go} /> : <UnitRow key={e.id} u={units.find((u) => u.id === e.id)!} p={p} cur={cur} go={go} />)}
                        </div>
                      )}
                    </div>
                  )
                })
              )}
            </div>
          </nav>
        )}

        <article aria-labelledby="q-title" className="card reader">
          <div className="stack" style={{ gap: 10 }}>
            <div className="crumb-row">
              <span className="small-label">{crumb}</span>
              {cur.tag && <span className="chip gray">{cur.tag}</span>}
              <span className={'status ' + (review && isRateable ? review.rating : '')}>{statusText}</span>
              <button type="button" className="link-btn small today-btn" disabled={!online || todayIds[cur.id]} aria-pressed={!!todayIds[cur.id]} onClick={async () => {
                try {
                  const r = await api.prepToday(cur.id, cur.title)
                  setTodayIds({ ...todayIds, [cur.id]: true })
                  show({ text: `Added “${cur.title}” to today, 20 min.`, undo: async () => { await api.deleteTask(r.task_id); setTodayIds({ ...todayIds, [cur.id]: false }) } })
                } catch (e) { setErr((e as Error).message) }
              }}>{todayIds[cur.id] ? 'In today' : 'Add to today'}</button>
            </div>
            <h2 id="q-title">{cur.title}</h2>
            {cur.kind === 'sub' && (
              <div className="steps" role="group" aria-label="Questions in this deep-dive">
                {(cur.entry.questions ?? []).map((qq, i) => {
                  const r = p.reviews[qq.id]
                  return <button key={qq.id} type="button" className={r?.rating ?? ''} aria-current={qq.id === cur.id ? 'step' : undefined}
                    aria-label={`Question ${i + 1}: ${qq.title}. ${r ? ratingName[r.rating] : 'Not practised'}`} title={qq.title} onClick={() => go(qq.id)}>{i + 1}</button>
                })}
              </div>
            )}
          </div>

          {blanks.has(cur.id) && <FillBox key={cur.id} blank={blanks.get(cur.id)!} online={online} onSaved={async (t) => { show({ text: t }); await refresh() }} />}

          {!shown ? (
            <Cover key={cur.id} reveal={() => setRevealed({ ...revealed, [cur.id]: true })} />
          ) : (
            <Reading u={cur} p={p} online={online} refresh={refresh} />
          )}

          <div className="rate-area">
            <Toast toast={toast} onDone={() => show(null)} />
            <div className="rate-row">
              {isRateable && (
                <>
                  <span style={{ fontSize: 14, fontWeight: 500, color: 'var(--ink-2)' }}>How did it go?</span>
                  <div className="ratings" role="group" aria-label="Rate your answer">
                    {RATINGS.map((r) => (
                      <button key={r.id} type="button" aria-pressed={review?.rating === r.id && !review.due} disabled={!online} onClick={() => rate(r.id)}>
                        <span>{r.label}</span><small>{r.when}</small>
                      </button>
                    ))}
                  </div>
                </>
              )}
              {(cur.kind === 'advice' || cur.kind === 'intro') && <span className="meta" style={{ fontSize: 14 }}>Notes for you aren’t rated or scheduled.</span>}
              {cur.kind === 'practice' && <span className="meta" style={{ fontSize: 14 }}>Tick a problem once you’ve coded it end to end.</span>}
              <span style={{ flex: 1 }} />
              <button type="button" className="circle-btn" style={{ width: 44, height: 44 }} aria-label="Previous question" onClick={() => { const i = units.indexOf(cur); go(units[(i - 1 + units.length) % units.length].id) }}>
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>
              </button>
              <button type="button" className="pill primary" onClick={() => go(nextId(cur.id))}>
                Next<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
              </button>
            </div>
            {isRateable && (
              <label className="check-label">
                <input type="checkbox" checked={autoNext} onChange={() => { setAutoNext(!autoNext); pref.set('autonext', !autoNext) }} />
                Go to the next question after rating
              </label>
            )}
            {err && <p className="hint error" style={{ padding: 0 }} role="alert">{err}</p>}
          </div>
        </article>
      </div>

      {palette && <Palette units={units} due={dueUnits} p={p} go={go} close={() => setPalette(false)} />}
    </div>
  )
}

function dotClass(u: Unit, p: PrepData) {
  if (!rateable(u)) return 'dot note'
  const r = p.reviews[u.id]
  return 'dot' + (r ? ' ' + r.rating : '')
}

// Needs your answer: write each blank once, in your words; it goes into the prep file in place of the blank.
function FillBox({ blank, online, onSaved }: { blank: Blank; online: boolean; onSaved: (text: string) => Promise<void> }) {
  const [vals, setVals] = useState<string[]>(blank.placeholders.map(() => ''))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      for (let i = 0; i < blank.placeholders.length; i++) {
        if (vals[i].trim()) await api.prepFill(blank.id, blank.placeholders[i], vals[i])
      }
      await onSaved('Saved to the prep file.')
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section aria-labelledby="fill-h" className="fillbox">
      <div className="stack" style={{ gap: 4 }}>
        <h3 id="fill-h">Needs your answer</h3>
        <p>This answer has {blank.placeholders.length === 1 ? 'a blank' : `${blank.placeholders.length} blanks`} only you can fill. Write it once, with the real numbers; it goes into the prep file in place of the blank.</p>
      </div>
      {blank.placeholders.map((ph, i) => (
        <label key={i} className="stack" style={{ gap: 6 }}>
          <span className="fill-label">{ph.replace(/^\[|\]$/g, '')}</span>
          <textarea className="field" rows={3} id={`fill-${i}`} placeholder="In your words, with the real numbers" value={vals[i]}
            onChange={(e) => setVals(vals.map((v, j) => (j === i ? e.target.value : v)))} />
        </label>
      ))}
      {err && <p className="hint error" role="alert" style={{ padding: 0 }}>{err}</p>}
      <div className="btn-row">
        <button type="button" className="pill primary small" disabled={busy || !online || vals.every((v) => !v.trim())} onClick={save}>Save to the prep file</button>
        <span className="fill-note">Replaces the blank in your prep file; edits in the file show up here.</span>
      </div>
    </section>
  )
}

function UnitRow({ u, p, cur, go, flat, showDue }: { u: Unit; p: PrepData; cur: Unit; go: (id: string) => void; flat?: boolean; showDue?: boolean }) {
  if (!u) return null
  const r = p.reviews[u.id]
  const on = u.id === cur.id
  return (
    <button type="button" className={'qitem' + (flat ? ' flat' : '')} aria-current={on ? 'true' : 'false'} onClick={() => go(u.id)}>
      <span className={dotClass(u, p)} role="img" aria-label={!rateable(u) ? 'Note' : r ? ratingName[r.rating] : 'Not practised'} />
      <span className="t">{u.title}{flat && <small>{u.kind === 'sub' ? u.entry.title : u.secTitle}</small>}</span>
      {!r?.due && p.blanks?.some((b) => b.id === u.id) && <span className="meta2 fill">Fill in</span>}
      {r?.due && <span className="meta2 due">{showDue ? (r.due_on < p.today ? 'since ' + new Date(r.due_on + 'T00:00:00').toLocaleDateString('en-GB', { day: 'numeric', month: 'short' }) : 'today') : 'Due'}</span>}
    </button>
  )
}

function TopicRow({ e, p, cur, units, go }: { e: Entry; p: PrepData; cur: Unit; units: Unit[]; go: (id: string) => void }) {
  const subs = units.filter((u) => u.kind === 'sub' && u.entry.id === e.id)
  const got = subs.filter((u) => p.reviews[u.id]?.rating === 'got').length
  const rated = subs.filter((u) => p.reviews[u.id]).length
  const due = subs.some((u) => p.reviews[u.id]?.due)
  const on = cur.kind === 'sub' && cur.entry.id === e.id
  const target = subs.find((u) => p.reviews[u.id]?.due) ?? subs.find((u) => p.reviews[u.id]?.rating !== 'got') ?? subs[0]
  const cls = !rated ? 'dot' : got === subs.length ? 'dot got' : 'dot shaky'
  return (
    <button type="button" className="qitem" aria-current={on ? 'true' : 'false'} onClick={() => target && go(target.id)}>
      <span className={cls} role="img" aria-label={`${got} of ${subs.length} confident`} />
      <span className="t">{e.title}</span>
      <span className={'meta2' + (due ? ' due' : '')}>{due ? 'Due' : `${got}/${subs.length}`}</span>
    </button>
  )
}

function Cover({ reveal }: { reveal: () => void }) {
  const [on, setOn] = useState(() => pref.get('timer', true))
  const [left, setLeft] = useState(120)
  const [running, setRunning] = useState(true)
  useEffect(() => {
    if (!on || !running || left <= 0) return
    const t = setTimeout(() => setLeft((l) => l - 1), 1000)
    return () => clearTimeout(t)
  }, [on, running, left])
  const text = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`
  return (
    <div className="cover">
      <strong>Answer it out loud first</strong>
      <p>Aim for about two minutes, as you would in the interview. Then reveal the answer and compare.</p>
      {on ? (
        <div className="btn-row">
          <span role="timer" aria-label={`Time left: ${text}`} className={'timer' + (left === 0 ? ' up' : '')}>{text}</span>
          <button type="button" className="pill secondary tiny" onClick={() => { if (left === 0) { setLeft(120); setRunning(true) } else setRunning(!running) }}>
            {left === 0 ? 'Restart' : running ? 'Pause' : 'Resume'}
          </button>
          <button type="button" className="link-btn small" onClick={() => { setOn(false); pref.set('timer', false) }}>Turn off timer</button>
          {left === 0 && <span className="warn-text" style={{ fontSize: 14 }}>Time. Reveal and compare.</span>}
        </div>
      ) : (
        <button type="button" className="link-btn small" style={{ padding: 0 }} onClick={() => { setOn(true); setLeft(120); setRunning(true); pref.set('timer', true) }}>Use a 2:00 timer</button>
      )}
      <button type="button" className="pill primary" onClick={reveal}>Show answer</button>
    </div>
  )
}

function Segs({ segs }: { segs: Seg[] }) {
  return <>{segs.map((g, i) => <span key={i} className={g.k === 'b' ? 'seg-b' : g.k === 'fill' ? 'seg-fill' : g.k === 'code' ? 'seg-code' : undefined} style={g.k === 'i' ? { fontStyle: 'italic' } : undefined}>{g.t}</span>)}</>
}

function Blocks({ blocks, collapse }: { blocks: Block[]; collapse?: boolean }) {
  const [more, setMore] = useState(false)
  const out: ReactNode[] = []
  blocks.forEach((b, i) => {
    if (b.type === 'answer') {
      const paras = b.paras ?? []
      const long = collapse && paras.length > 4
      const visible = long && !more ? paras.slice(0, 2) : paras
      out.push(
        <section key={i} aria-label="Model answer" className="answer">
          {i === 0 && collapse && <h3 className="caps-label">Model answer</h3>}
          {visible.map((pp, j) => <p key={j}><Segs segs={pp} /></p>)}
          {long && <button type="button" className="link-btn small" style={{ alignSelf: 'flex-start', padding: 0 }} aria-expanded={more} onClick={() => setMore(!more)}>
            {more ? 'Show less' : `Show the rest of the answer (${paras.length - 2} more paragraphs)`}</button>}
        </section>,
      )
    } else if (b.type === 'notes') {
      out.push(<div key={i} className="notes"><span className="caps-label">Tie it to your experience</span>{(b.paras ?? []).map((pp, j) => <p key={j}><Segs segs={pp} /></p>)}</div>)
    } else if (b.type === 'para') {
      out.push(<div key={i} className="answer">{(b.paras ?? []).map((pp, j) => <p key={j} className="para"><Segs segs={pp} /></p>)}</div>)
    } else if (b.type === 'list') {
      out.push(<div key={i} className="answer"><ul>{(b.items ?? []).map((it, j) => <li key={j}><Segs segs={it} /></li>)}</ul></div>)
    } else if (b.type === 'table') {
      out.push(
        <div key={i} className="mdtable"><table>
          <thead><tr>{(b.head ?? []).map((h, j) => <th key={j} scope="col">{h}</th>)}</tr></thead>
          <tbody>{(b.rows ?? []).map((r, j) => <tr key={j}>{r.map((c, k) => <td key={k}><Segs segs={c} /></td>)}</tr>)}</tbody>
        </table></div>,
      )
    }
  })
  return <>{out}</>
}

function Reading({ u, p, online, refresh }: { u: Unit; p: PrepData; online: boolean; refresh: () => Promise<void> }) {
  const [fu, setFu] = useState(-1)
  useEffect(() => setFu(-1), [u.id])
  const c = u.content
  return (
    <>
      <Blocks key={u.id} blocks={c.blocks} collapse={rateable(u)} />
      {u.kind === 'practice' && (
        <section aria-label="Practice problems" className="stack">
          <p style={{ margin: 0, fontSize: 15, lineHeight: 1.55, color: 'var(--ink-2)' }}>Code each one end to end in 60 to 90 minutes, explaining as you go, then tick it.</p>
          <div className="practice-list">
            {(u.entry.practice ?? []).map((it) => {
              const done = !!p.practice[u.id]?.[it.id]
              return (
                <label key={it.id} className="practice-item">
                  <input type="checkbox" checked={done} disabled={!online} onChange={async () => { await api.practice(u.id, it.id, !done).catch(() => {}); await refresh() }} />
                  <span><strong>{it.name}</strong><span className="idea"><Segs segs={it.idea} /></span></span>
                </label>
              )
            })}
          </div>
        </section>
      )}
      {c.follow.length > 0 && (
        <section aria-label="Follow-up questions" className="stack" style={{ gap: 10 }}>
          <h3 className="caps-label">Follow-ups they’ll ask · {c.follow.length}</h3>
          <div className="followups">
            {c.follow.map((f, i) => (
              <div key={i} className="fu">
                <button type="button" aria-expanded={fu === i} onClick={() => setFu(fu === i ? -1 : i)}><Chevron rotate={fu === i ? 90 : 0} />{f.q}</button>
                {fu === i && <div className="fu-body"><Blocks blocks={f.blocks} /></div>}
              </div>
            ))}
          </div>
        </section>
      )}
      {c.resources.length > 0 && (
        <div className="stack" style={{ gap: 10 }}>
          <h3 className="caps-label">Go deeper</h3>
          <div className="res-chips">
            {c.resources.map((r) => <a key={r} href={'https://www.google.com/search?q=' + encodeURIComponent(r)} target="_blank" rel="noopener noreferrer">{r}</a>)}
          </div>
        </div>
      )}
    </>
  )
}

function Palette({ units, due, p, go, close }: { units: Unit[]; due: Unit[]; p: PrepData; go: (id: string) => void; close: () => void }) {
  const [q, setQ] = useState('')
  const input = useRef<HTMLInputElement>(null)
  const [sel, setSel] = useState(0)
  useEffect(() => { input.current?.focus() }, [])
  const ql = q.trim().toLowerCase()
  const list = (ql ? units.filter((u) => (u.title + ' ' + u.secTitle + ' ' + (u.kind === 'sub' ? u.entry.title : '')).toLowerCase().includes(ql)) : due).slice(0, 8)
  return (
    <div className="palette-wrap" onKeyDown={(e) => {
      if (e.key === 'Escape') close()
      if (e.key === 'ArrowDown') { e.preventDefault(); setSel(Math.min(list.length - 1, sel + 1)) }
      if (e.key === 'ArrowUp') { e.preventDefault(); setSel(Math.max(0, sel - 1)) }
      if (e.key === 'Enter' && list[sel]) { e.preventDefault(); go(list[sel].id) }
    }}>
      <button type="button" className="sheet-backdrop" aria-label="Close" tabIndex={-1} onClick={close} />
      <div className="palette" role="dialog" aria-label="Jump to a question">
        <div className="palette-top">
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7" /><path d="M20 20l-3.5-3.5" /></svg>
          <label htmlFor="jump" className="sr-only">Jump to a question</label>
          <input id="jump" ref={input} type="search" value={q} onChange={(e) => { setQ(e.target.value); setSel(0) }} placeholder="Type a topic, e.g. replication" />
          <span className="meta">esc</span>
        </div>
        <p className="caps-label" style={{ fontSize: 12, padding: '10px 18px 4px' }}>{ql ? 'Matches' : due.length ? 'Due to revise' : 'Nothing due'}</p>
        <div className="palette-list">
          {list.map((u, i) => (
            <button key={u.id} type="button" className="qitem flat" aria-current={i === sel ? 'true' : 'false'} onMouseEnter={() => setSel(i)} onClick={() => go(u.id)}>
              <span className={dotClass(u, p)} aria-hidden="true" />
              <span className="t">{u.title}<small>{u.kind === 'sub' ? u.entry.title : u.secTitle}</small></span>
            </button>
          ))}
          {ql && list.length === 0 && <p className="meta" style={{ margin: 0, padding: '14px 10px', fontSize: 14 }}>Nothing matches “{q}”.</p>}
        </div>
      </div>
    </div>
  )
}
