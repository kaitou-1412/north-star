import { useEffect, useRef, useState } from 'react'
import { api, type Application, type Budget, type Goal, type RoutineItem } from '../api'
import { Link, SectionError, Skeleton, Toast, fmtMin, shortDate, useData, useOnline, useToast, type ToastState } from '../ui'

const STAGES = ['drafted', 'applied', 'interviewing', 'offer'] as const
const stageLabel: Record<string, string> = { drafted: 'Drafted', applied: 'Applied', interviewing: 'Interviewing', offer: 'Offer', closed: 'Closed' }
const groupOrder = ['interviewing', 'offer', 'applied', 'drafted']
const dueChip: Record<string, string> = { Overdue: 'red', Today: 'orange', 'No date': 'gray' }
const REASONS = [
  { id: 'rejected', label: 'Rejected', hint: 'They said no. Counts as a response.' },
  { id: 'withdrew', label: 'I withdrew', hint: 'You stopped the process yourself.' },
  { id: 'no_reply', label: 'No reply', hint: 'No answer after a fair wait, usually 3 to 4 weeks.' },
]
const reasonLabel = (id: string) => REASONS.find((r) => r.id === id)?.label ?? id

type Sheet = { mode: 'add' | 'edit'; draft: Application; closing: boolean; reason: string } | null

const blank: Application = { id: 0, company: '', role: '', stage: 'applied', last_touch: '', next_action: '', next_date: '', note: '', link: '', closed_at: '', close_reason: '' }

export default function Career() {
  const { data: c, error, refresh, slow } = useData(api.career)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const [sheet, setSheet] = useState<Sheet>(null)
  const [closedOpen, setClosedOpen] = useState(false)
  const [inToday, setInToday] = useState<Record<number, boolean>>({})
  const { toast, show } = useToast()
  const online = useOnline()

  const setErrOf = (e: unknown) => setErr((e as Error).message)
  const act = async (fn: () => Promise<unknown>, t?: ToastState) => {
    setBusy(true)
    setErr('')
    try {
      await fn()
      show(t ? { ...t, undo: t.undo ? async () => { try { await t.undo!() } catch (e) { setErrOf(e) } await refresh() } : undefined } : null)
      await refresh()
      return true
    } catch (e) {
      setErr((e as Error).message)
      return false
    } finally {
      setBusy(false)
    }
  }

  if (!c) {
    if (error) return <div className="page"><SectionError what="your career page" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={4} />}</div>
  }
  const disabled = busy || !online
  const restore = (a: Application) => () => api.saveApplication(a).then(refresh)

  return (
    <div className="page">
      <header className="header-row">
        <div className="stack" style={{ gap: 6 }}>
          <h1 className="title">Career</h1>
          <p className="lede" style={{ margin: 0 }}>Your career goals, the actions that move them, and where everything stands.</p>
        </div>
        <button className="pill primary" disabled={disabled} onClick={() => setSheet({ mode: 'add', draft: { ...blank }, closing: false, reason: 'rejected' })}>Add application</button>
      </header>
      {err && <p className="hint error" role="alert">{err}</p>}

      {c.goals.length > 0 && (
        <section aria-labelledby="goals-h" className="stack">
          <div className="section-head">
            <h2 id="goals-h" className="section">Goals</h2>
            <span className="meta">Progress counts finished actions, not intentions</span>
          </div>
          <div className="goals">{c.goals.map((g) => <GoalCard key={g.key} g={g} />)}</div>
        </section>
      )}

      <div className="stack funnel-wrap" style={{ gap: 10 }}>
        <section aria-label="Pipeline at a glance" className="card funnel">
          {STAGES.map((k, i) => (
            <div key={k} style={{ display: 'contents' }}>
              {i > 0 && (
                <div className="funnel-arrow" aria-hidden="true">
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><path d="M9 6l6 6-6 6" /></svg>
                </div>
              )}
              <div className="funnel-step"><span>{stageLabel[k]}</span><strong>{c.funnel[k] ?? 0}</strong></div>
            </div>
          ))}
          <div className="funnel-step closed"><span>Closed</span><strong>{c.closed.length}</strong></div>
        </section>
        <p className="meta" style={{ margin: 0, padding: '0 4px' }}>{c.response_line}</p>
      </div>

      <section aria-labelledby="needs-h" className="stack">
        <div className="section-head">
          <h2 id="needs-h" className="section">Needs you</h2>
          <span className="meta">{c.needs.length ? `${c.needs.length} left` : 'All clear'}</span>
        </div>
        <Toast toast={toast} onDone={() => show(null)} where="needs" />
        <div className="card list">
          {c.needs.length === 0 ? (
            <div className="empty"><p>Nothing is due. New follow-ups appear here on their date.</p></div>
          ) : (
            c.needs.map((n) => (
              <div key={n.id} className="need">
                <span className="need-body">
                  <span className="need-text"><strong>{n.company}</strong><span>{n.next_action}</span></span>
                  <span className={'chip ' + (dueChip[n.due] ?? 'gray')}>{n.due}</span>
                  <button type="button" className="link-btn small" disabled={disabled || inToday[n.id]} aria-pressed={!!inToday[n.id]} onClick={async () => {
                    try {
                      const r = await api.applicationToday(n.id)
                      setInToday({ ...inToday, [n.id]: true })
                      show({ where: 'needs', text: `Added “${n.company}: ${n.next_action}” to today.`, undo: async () => { await api.deleteTask(r.task_id); setInToday({ ...inToday, [n.id]: false }) } })
                    } catch (e) { setErr((e as Error).message) }
                  }}>{inToday[n.id] ? 'In today' : 'Add to today'}</button>
                  <button className="pill secondary small" disabled={disabled} onClick={() => {
                    const before: Application = { ...n }
                    act(() => api.completeNext(n.id), { where: 'needs', text: `Marked the ${n.company} follow-up done.`, undo: restore(before) })
                  }}>Mark done</button>
                </span>
              </div>
            ))
          )}
        </div>
      </section>

      <section aria-labelledby="pipe-h" className="stack">
        <div className="section-head">
          <h2 id="pipe-h" className="section">Pipeline</h2>
          <span className="meta">{c.open} open</span>
        </div>
        <Toast toast={toast} onDone={() => show(null)} where="pipe" />
        <div className="card" style={{ overflow: 'hidden' }}>
          {groupOrder.filter((k) => (c.groups[k] ?? []).length > 0).map((k) => (
            <Group key={k} title={stageLabel[k]} rows={c.groups[k] ?? []} lastCol="Next" onOpen={(a) => setSheet({ mode: 'edit', draft: { ...a }, closing: false, reason: 'rejected' })} />
          ))}
          {c.closed.length > 0 && (
            <Group title="Closed" rows={c.closed} lastCol="Outcome" muted collapsible open={closedOpen} onToggle={() => setClosedOpen(!closedOpen)}
              onOpen={(a) => setSheet({ mode: 'edit', draft: { ...a }, closing: false, reason: 'rejected' })} />
          )}
          {c.open === 0 && c.closed.length === 0 && <div className="empty"><p>No applications yet. Add your first one above.</p></div>}
        </div>
      </section>

      <div className="two-col">
        <section aria-labelledby="prep-h" className="stack">
          <h2 id="prep-h" className="section" style={{ padding: '0 4px' }}>Prep</h2>
          <Toast toast={toast} onDone={() => show(null)} where="prep" />
          <div className="card padded">
            {c.milestones.map((m) => {
              const done = m.value >= m.total
              return (
                <div key={m.id} className="milestone">
                  <div className="milestone-body">
                    <div className="milestone-top">
                      <span>{m.label}</span>
                      <span className={done ? 'done' : ''}>{done ? 'Done' : `${fmtN(m.value)} of ${fmtN(m.total)}`}</span>
                    </div>
                    <div className="bar"><div className={done ? 'done' : ''} style={{ width: `${Math.min(100, (m.value / Math.max(1, m.total)) * 100)}%` }} /></div>
                    <span className="source">{m.source_text}</span>
                  </div>
                  {m.can_add && (
                    <button type="button" className="circle-btn" disabled={disabled} aria-label={`Log one more ${m.unit || 'step'} for ${m.label}`} title={`Log one more ${m.unit || 'step'}`}
                      onClick={() => act(() => api.addMilestone(m.id, 1), { where: 'prep', text: `Logged 1 ${m.unit || 'step'}. ${m.label}: ${fmtN(m.value + 1)} of ${fmtN(m.total)}.`, undo: () => api.addMilestone(m.id, -1).then(refresh) })}>+</button>
                  )}
                  {m.kind === 'prep' && <Link href="/prep" className="link-btn small" style={{ textDecoration: 'none', display: 'inline-flex', alignItems: 'center' }}>Practise</Link>}
                  {m.kind === 'project' && m.href && <Link href={m.href} className="link-btn small" style={{ textDecoration: 'none', display: 'inline-flex', alignItems: 'center' }}>{m.link_label || 'Open project'}</Link>}
                </div>
              )
            })}
          </div>
        </section>
        <Routine routine={c.routine} budget={c.budget} disabled={disabled} act={act} toast={toast} show={show} />
      </div>

      {sheet && <AppSheet sheet={sheet} setSheet={setSheet} disabled={disabled} act={act} restore={restore} />}
    </div>
  )
}

// A reply that hasn't come in 7+ days is a follow-up waiting to happen: say so where it shows.
const daysSince = (d: string) => Math.floor((Date.now() - new Date(d + 'T00:00:00').getTime()) / 86_400_000)
const stale = (a: Application) => !a.closed_at && !!a.last_touch && a.stage !== 'drafted' && daysSince(a.last_touch) >= 7

const fmtN = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1))

function GoalCard({ g }: { g: Goal }) {
  const label = g.measure === 'stage' ? 'Offer' : 'AI engineering'
  return (
    <article aria-labelledby={'g-' + g.key} className="card goal">
      <div className="stack" style={{ gap: 4 }}>
        <span className="small-label" style={{ color: g.status === 'soon' ? 'var(--muted)' : undefined }}>{[label, g.status === 'soon' ? 'Soon' : '', g.when].filter(Boolean).join(' · ')}</span>
        <h3 id={'g-' + g.key}>{g.title}</h3>
        {g.detail && <span className="detail">{g.detail}</span>}
      </div>
      {g.measure === 'stage' ? (
        <div className="stage-track" role="img" aria-label={`Furthest stage reached: ${g.stage_index >= 0 ? stageLabel[STAGES[g.stage_index]] : 'none yet'}`}>
          {STAGES.map((s, i) => (
            <div key={s} className={i === g.stage_index ? 'current' : ''}>
              <span className={'bar6' + (i <= g.stage_index ? ' on' : '')} />
              <span>{stageLabel[s]}</span>
            </div>
          ))}
        </div>
      ) : (
        <div className="stack" style={{ gap: 6 }}>
          <div className="seg-track" role="img" aria-label={`${g.proven} of ${g.total} proven, ${g.proof_due} need proof`} style={{ gridTemplateColumns: `repeat(${Math.max(1, g.total)}, minmax(0, 1fr))` }}>
            {g.segments.map((s, i) => <span key={i} className={s} />)}
          </div>
          <span className="meta" style={{ fontSize: 12 }}>{g.proven} of {g.total} proven{g.proof_due ? ` · ${g.proof_due} ${g.proof_due === 1 ? 'needs' : 'need'} proof` : ''}</span>
        </div>
      )}
      <div className="stack" style={{ gap: 0 }}>
        <span className="meta" style={{ fontWeight: 500, paddingBottom: 2 }}>What moves it{g.measure === 'stage' ? ' · this week' : ''}</span>
        {g.drivers.map((d) => (
          <Link key={d.label} href={d.href} className="driver">
            <span className="flex">{d.label}</span>
            <span className={'mini-bar' + (g.measure === 'proof' ? ' green' : '')} aria-hidden="true"><span style={{ width: `${d.of ? Math.min(100, (d.value / d.of) * 100) : 0}%` }} /></span>
            <span className="val">{fmtN(d.value)}<span> / {fmtN(d.of)}</span></span>
          </Link>
        ))}
      </div>
      <Link href={g.next_href || '#'} className="next-line">
        <span className="small-label">Next</span>
        <span className="text">{g.next}</span>
      </Link>
    </article>
  )
}

function Group({ title, rows, lastCol, onOpen, muted, collapsible, open = true, onToggle }: {
  title: string; rows: Application[]; lastCol: string; onOpen: (a: Application) => void; muted?: boolean; collapsible?: boolean; open?: boolean; onToggle?: () => void
}) {
  return (
    <div className="group">
      <div className="group-head">
        <h3 style={{ color: muted ? 'var(--muted)' : undefined }}>{title}</h3>
        <span className="meta flex">{rows.length}</span>
        {collapsible && <button type="button" className="link-btn small" aria-expanded={open} onClick={onToggle}>{open ? 'Hide' : 'Show'}</button>}
      </div>
      {open && (
        <div className="rows">
          <div className="rows-inner">
            <div className="row-grid row-head" aria-hidden="true"><span>Company</span><span>Role</span><span>Last touch</span><span>{lastCol}</span><span /></div>
            {rows.map((a) => {
              const next = a.closed_at
                ? `${reasonLabel(a.close_reason)}, ${shortDate(a.closed_at)} (was ${stageLabel[a.stage] ?? a.stage})`
                : a.next_action ? `${a.next_action}${a.next_date ? ', ' + shortDate(a.next_date) : ''}` : 'No next step'
              return (
                <button key={a.id} type="button" className="row-grid prow" onClick={() => onOpen(a)} aria-label={`Edit ${a.company}: ${a.role || 'no role'}, ${next}`}>
                  <span className="company" style={{ color: muted ? 'var(--muted)' : undefined }}>{a.company}</span>
                  <span className="ink2">{a.role || <span className="muted">No role yet</span>}</span>
                  <span className={stale(a) ? 'warn-text' : 'muted'} data-label="Last touch">{a.last_touch ? shortDate(a.last_touch) : 'Unknown'}{stale(a) ? ` · ${daysSince(a.last_touch)} days, no reply` : ''}</span>
                  <span className={a.next_action || a.closed_at ? 'ink2' : 'muted'} data-label={lastCol}>{next}</span>
                  <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="var(--unchecked)" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
                </button>
              )
            })}
          </div>
        </div>
      )}
    </div>
  )
}

function AppSheet({ sheet, setSheet, disabled, act, restore }: {
  sheet: NonNullable<Sheet>; setSheet: (s: Sheet) => void; disabled: boolean
  act: (fn: () => Promise<unknown>, t?: ToastState) => Promise<boolean>; restore: (a: Application) => () => Promise<void>
}) {
  const d = sheet.draft
  const first = useRef<HTMLInputElement>(null)
  const original = useRef(d)
  useEffect(() => {
    first.current?.focus()
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setSheet(null) }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [setSheet])
  const set = (k: keyof Application) => (e: { target: { value: string } }) => setSheet({ ...sheet, draft: { ...d, [k]: e.target.value } })
  const close = () => setSheet(null)
  const before = original.current

  const save = async () => {
    if (!d.company.trim()) return
    if (sheet.mode === 'add') {
      let newId = 0
      const ok = await act(async () => { newId = (await api.addApplication({ ...d, company: d.company.trim() })).id },
        { where: 'pipe', text: `Added ${d.company.trim()} to ${stageLabel[d.stage]}.`, undo: () => api.deleteApplication(newId) })
      if (ok) close()
    } else {
      const ok = await act(() => api.saveApplication({ ...d, company: d.company.trim() }), { where: 'pipe', text: `Saved ${d.company.trim()}.`, undo: restore(before) })
      if (ok) close()
    }
  }

  const title = sheet.mode === 'add' ? 'Add application' : sheet.closing ? `Close ${d.company}?` : d.company
  const sub = sheet.mode === 'add' ? 'Only company and stage are needed. Everything else can wait.'
    : sheet.closing ? 'It leaves the pipeline and counts under Closed, so the funnel stays honest. You can reopen it any time.'
      : d.closed_at ? `Closed: ${reasonLabel(d.close_reason)}, ${shortDate(d.closed_at)}.` : `Last touch ${d.last_touch ? shortDate(d.last_touch) : 'unknown'}.`

  return (
    <div className="sheet-wrap">
      <button type="button" className="sheet-backdrop" aria-label="Close" tabIndex={-1} onClick={close} />
      <div className="sheet" role="dialog" aria-modal="true" aria-labelledby="sheet-h">
        <div>
          <h2 id="sheet-h">{title}</h2>
          <p className="sub">{sub}</p>
        </div>
        {!sheet.closing ? (
          <form className="stack" style={{ gap: 16 }} onSubmit={(e) => { e.preventDefault(); save() }}>
            <div className="form-grid">
              <label className="label"><span>Company</span><input ref={first} className="field" required value={d.company} onChange={set('company')} /></label>
              <label className="label"><span>Role</span><input className="field" value={d.role} onChange={set('role')} /></label>
            </div>
            <div role="group" aria-labelledby="stage-l" className="stack" style={{ gap: 6 }}>
              <span id="stage-l" style={{ fontSize: 13, fontWeight: 600, color: 'var(--ink-2)' }}>Stage</span>
              <div className="segmented">
                {STAGES.map((s) => <button key={s} type="button" aria-pressed={d.stage === s} onClick={() => setSheet({ ...sheet, draft: { ...d, stage: s } })}>{stageLabel[s]}</button>)}
              </div>
            </div>
            <div className="form-grid next-row">
              <label className="label"><span>Next step</span><input className="field" value={d.next_action} onChange={set('next_action')} placeholder="For example: follow up by email" /></label>
              <label className="label"><span>By</span><input className="field" type="date" value={d.next_date} onChange={set('next_date')} /></label>
            </div>
            <label className="label"><span>Job link</span><input className="field" type="url" value={d.link} onChange={set('link')} placeholder="https://" /></label>
            <label className="label"><span>Notes</span><textarea className="field" rows={3} value={d.note} onChange={set('note')} placeholder="Who you spoke to, what they asked, salary range" /></label>
            <div className="sheet-foot">
              <span style={{ display: 'flex' }}>
                {sheet.mode === 'edit' && !d.closed_at && <button type="button" className="link-btn danger" onClick={() => setSheet({ ...sheet, closing: true })}>Close application…</button>}
                {sheet.mode === 'edit' && d.closed_at && (
                  <button type="button" className="link-btn" disabled={disabled} onClick={async () => {
                    const ok = await act(() => api.saveApplication({ ...d, closed_at: '', close_reason: '' }),
                      { where: 'pipe', text: `Reopened ${d.company} in ${stageLabel[d.stage]}.`, undo: restore(before) })
                    if (ok) close()
                  }}>Reopen</button>
                )}
              </span>
              <span className="btn-row">
                <button type="button" className="pill secondary" onClick={close}>Cancel</button>
                <button type="submit" className="pill primary" disabled={disabled || !d.company.trim()}>{sheet.mode === 'add' ? 'Add' : 'Save'}</button>
              </span>
            </div>
          </form>
        ) : (
          <>
            <fieldset style={{ margin: 0, padding: 0, border: 0, display: 'flex', flexDirection: 'column', gap: 4 }}>
              <legend style={{ padding: '0 0 6px', fontSize: 13, fontWeight: 600, color: 'var(--ink-2)' }}>Why is it closing?</legend>
              {REASONS.map((r) => (
                <label key={r.id} className={'reason' + (sheet.reason === r.id ? ' on' : '')}>
                  <input type="radio" name="close-reason" checked={sheet.reason === r.id} onChange={() => setSheet({ ...sheet, reason: r.id })} />
                  <span><span style={{ fontSize: 15 }}>{r.label}</span><small>{r.hint}</small></span>
                </label>
              ))}
            </fieldset>
            <div className="btn-row" style={{ justifyContent: 'flex-end' }}>
              <button type="button" className="pill secondary" onClick={() => setSheet({ ...sheet, closing: false })}>Back</button>
              <button type="button" className="pill danger" disabled={disabled} onClick={async () => {
                const ok = await act(() => api.closeApplication(d.id, sheet.reason),
                  { where: 'pipe', text: `Closed ${d.company} as ${reasonLabel(sheet.reason).toLowerCase()}.`, undo: restore(before) })
                if (ok) close()
              }}>Close application</button>
            </div>
          </>
        )}
      </div>
    </div>
  )
}

const DAYS = [
  { bit: 1, short: 'M', full: 'Monday' }, { bit: 2, short: 'T', full: 'Tuesday' }, { bit: 3, short: 'W', full: 'Wednesday' },
  { bit: 4, short: 'T', full: 'Thursday' }, { bit: 5, short: 'F', full: 'Friday' }, { bit: 6, short: 'S', full: 'Saturday' }, { bit: 0, short: 'S', full: 'Sunday' },
]

function Routine({ routine, budget, disabled, act, toast, show }: {
  routine: RoutineItem[]; budget: Budget; disabled: boolean
  act: (fn: () => Promise<unknown>, t?: ToastState) => Promise<boolean>; toast: ToastState; show: (t: ToastState) => void
}) {
  const [draft, setDraft] = useState<{ rows: RoutineItem[]; budget: Budget } | null>(null)
  const budgetText = `${fmtMin(budget.weekday)} each weekday · ${fmtMin(budget.saturday)} Saturday · ${fmtMin(budget.sunday)} Sunday`
  const setRow = (i: number, r: RoutineItem) => draft && setDraft({ ...draft, rows: draft.rows.map((x, j) => (j === i ? r : x)) })
  return (
    <section aria-labelledby="routine-h" className="stack">
      <div className="section-head" style={{ alignItems: 'center', minHeight: 36 }}>
        <h2 id="routine-h" className="section">Weekly routine</h2>
        {!draft && <button type="button" className="link-btn" disabled={disabled} onClick={() => setDraft({ rows: routine.map((r) => ({ ...r })), budget: { ...budget } })}>Edit</button>}
      </div>
      <Toast toast={toast} onDone={() => show(null)} where="routine" />
      {!draft ? (
        <>
          <div className="card padded">
            {routine.map((r, i) => <div key={i} className="routine-row"><span>{r.when}</span><span>{r.what}</span></div>)}
            <div className="routine-budget"><span>Time for tasks</span><span style={{ fontSize: 15 }}>{budgetText}</span></div>
          </div>
          <p className="meta" style={{ margin: 0, padding: '0 4px', lineHeight: 1.5 }}>The one copy of your routine. Claude reads it when planning, and Home’s pace and free time come from it.</p>
        </>
      ) : (
        <div className="card" style={{ padding: '8px 20px 16px', display: 'flex', flexDirection: 'column', gap: 4 }}>
          {draft.rows.map((r, i) => (
            <div key={i} className="routine-edit-row">
              <div className="day-toggles" role="group" aria-label={`Days for row ${i + 1}`}>
                {DAYS.map((d) => {
                  const on = (r.days & (1 << d.bit)) !== 0
                  return <button key={d.full} type="button" aria-pressed={on} aria-label={d.full} onClick={() => setRow(i, { ...r, days: r.days ^ (1 << d.bit) })}>{d.short}</button>
                })}
              </div>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                <label className="sr-only" htmlFor={`rt-${i}`}>What on these days</label>
                <input id={`rt-${i}`} className="field" value={r.what} onChange={(e) => setRow(i, { ...r, what: e.target.value })} />
                <button type="button" className="circle-btn" style={{ background: 'transparent', color: 'var(--muted)', fontSize: 20 }} aria-label={`Remove row ${i + 1}`}
                  onClick={() => setDraft({ ...draft, rows: draft.rows.filter((_, j) => j !== i) })}>×</button>
              </div>
            </div>
          ))}
          <button type="button" className="link-btn" style={{ alignSelf: 'flex-start' }} onClick={() => setDraft({ ...draft, rows: [...draft.rows, { days: 0, when: '', what: '' }] })}>Add a row</button>
          <div className="stack" style={{ gap: 8, paddingTop: 8, borderTop: '1px solid var(--hairline)' }}>
            <span className="meta" style={{ fontWeight: 600 }}>Time for tasks</span>
            {([['weekday', 'Each weekday'], ['saturday', 'Saturday'], ['sunday', 'Sunday']] as const).map(([k, label]) => (
              <div key={k} style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <span style={{ flex: 1, fontSize: 15 }}>{label}</span>
                <span className="stepper">
                  <button type="button" className="circle-btn" aria-label={`${label}: 30 minutes less`} onClick={() => setDraft({ ...draft, budget: { ...draft.budget, [k]: Math.max(0, draft.budget[k] - 30) } })}>−</button>
                  <output>{fmtMin(draft.budget[k])}</output>
                  <button type="button" className="circle-btn" aria-label={`${label}: 30 minutes more`} onClick={() => setDraft({ ...draft, budget: { ...draft.budget, [k]: Math.min(24 * 60, draft.budget[k] + 30) } })}>+</button>
                </span>
              </div>
            ))}
          </div>
          <div className="btn-row" style={{ justifyContent: 'flex-end', paddingTop: 12 }}>
            <button type="button" className="pill secondary" onClick={() => setDraft(null)}>Cancel</button>
            <button type="button" className="pill primary" disabled={disabled} onClick={async () => {
              const rows = draft.rows.filter((r) => r.what.trim())
              const prevRows = routine, prevBudget = budget
              const ok = await act(() => api.saveRoutine(rows, draft.budget), {
                where: 'routine', text: 'Saved your routine. Claude and Home use it from now on.',
                undo: () => api.saveRoutine(prevRows, prevBudget).then(() => window.dispatchEvent(new Event('focus'))),
              })
              if (ok) setDraft(null)
            }}>Save</button>
          </div>
        </div>
      )}
    </section>
  )
}
