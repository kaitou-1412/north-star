import { useState, type FormEvent } from 'react'
import { api, type Application } from '../api'
import { Problem, useData } from '../ui'

const stageOrder = [
  { key: 'offer', label: 'Offer' },
  { key: 'interviewing', label: 'Interviewing' },
  { key: 'applied', label: 'Applied' },
  { key: 'drafted', label: 'Drafted' },
]
const funnel = ['drafted', 'applied', 'interviewing', 'offer']
const funnelLabel: Record<string, string> = { drafted: 'Drafted', applied: 'Applied', interviewing: 'Interviewing', offer: 'Offer' }
const dueChip: Record<string, string> = { Overdue: 'red', Today: 'orange', 'No date': 'gray' }

function shortDate(d: string) {
  if (!d) return 'Unknown'
  const dt = new Date(d + 'T00:00:00')
  return dt.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
}

export default function Career() {
  const { data: c, error, refresh } = useData(api.career)
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true)
    setErr('')
    try {
      await fn()
      await refresh()
      return true
    } catch (e) {
      setErr((e as Error).message)
      return false
    } finally {
      setBusy(false)
    }
  }

  if (!c) return <div className="page"><Problem error={error} /></div>

  return (
    <div className="page">
      <header className="header-row">
        <div className="stack" style={{ gap: 6 }}>
          <h1 className="title">Career</h1>
          {c.goal && <p className="lede" style={{ margin: 0 }}>Goal: {c.goal}</p>}
        </div>
        <button className="pill primary" onClick={() => setAdding(!adding)} aria-expanded={adding}>
          {adding ? 'Cancel' : 'Add application'}
        </button>
      </header>

      {adding && <AddForm busy={busy} onSubmit={async (a) => { if (await act(() => api.addApplication(a))) setAdding(false) }} />}
      <Problem error={err || error} />

      <section aria-label="Pipeline at a glance" className="card funnel">
        {funnel.map((k, i) => (
          <div key={k} style={{ display: 'contents' }}>
            <div className="funnel-step">
              <span>{funnelLabel[k]}</span>
              <strong>{c.funnel[k] ?? 0}</strong>
            </div>
            {i < funnel.length - 1 && (
              <div className="funnel-arrow" aria-hidden="true">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><path d="M9 6l6 6-6 6" /></svg>
              </div>
            )}
          </div>
        ))}
      </section>

      <section aria-labelledby="needs-h" className="stack">
        <div className="section-head">
          <h2 id="needs-h" className="section">Needs you</h2>
          <span className="meta">{c.needs.length ? `${c.needs.length} left` : 'All clear'}</span>
        </div>
        <div className="card list">
          {c.needs.length === 0 ? (
            <div className="empty"><p>Nothing is due. New follow-ups appear here on their date.</p></div>
          ) : (
            c.needs.map((n) => (
              <div key={n.id} className="need">
                <span className="need-body">
                  <span className="need-text">
                    <strong>{n.company}</strong>
                    <span>{n.next_action}</span>
                  </span>
                  <span className={'chip ' + (dueChip[n.due] ?? 'gray')}>{n.due}</span>
                  <button className="pill secondary small" disabled={busy} onClick={() => act(() => api.completeNext(n.id))}>Mark done</button>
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
        <div className="card" style={{ overflow: 'hidden' }}>
          {stageOrder.filter((s) => (c.groups[s.key] ?? []).length > 0).map((s) => {
            const rows = c.groups[s.key] ?? []
            return (
              <div key={s.key} className="group">
                <div className="group-head"><h3>{s.label}</h3><span className="meta">{rows.length}</span></div>
                <div>
                  <table className="t">
                    <thead>
                      <tr>
                        <th scope="col" style={{ width: '24%' }}>Company</th>
                        <th scope="col" style={{ width: '30%' }}>Role</th>
                        <th scope="col" style={{ width: '14%' }}>Last touch</th>
                        <th scope="col" style={{ width: '32%' }}>Next</th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((a) => (
                        <tr key={a.id}>
                          <th scope="row" style={{ fontWeight: 600 }}>{a.company}</th>
                          <td>{a.role}</td>
                          <td className="muted">{shortDate(a.last_touch)}</td>
                          <td>{a.next_action ? `${a.next_action}${a.next_date ? ', ' + shortDate(a.next_date) : ''}` : <span className="meta">No next step</span>}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )
          })}
          {c.open === 0 && <div className="empty"><p>No applications yet. Add your first one above.</p></div>}
        </div>
      </section>

      <div className="two-col">
        <section aria-labelledby="prep-h" className="stack" style={{ flex: '1 1 340px', minWidth: 0 }}>
          <h2 id="prep-h" className="section" style={{ padding: '0 4px' }}>Prep</h2>
          <div className="card padded">
            {c.milestones.map((m) => {
              const done = m.value >= m.total
              return (
                <div key={m.id} className="milestone">
                  <div className="milestone-top">
                    <span>{m.label}</span>
                    <span className={done ? 'done' : ''}>{m.note || `${m.value} of ${m.total}`}</span>
                  </div>
                  <div className="bar"><div className={done ? 'done' : ''} style={{ width: `${Math.min(100, (m.value / m.total) * 100)}%` }} /></div>
                </div>
              )
            })}
          </div>
        </section>
        <section aria-labelledby="routine-h" className="stack" style={{ flex: '1 1 340px', minWidth: 0 }}>
          <div className="section-head">
            <h2 id="routine-h" className="section">Weekly routine</h2>
          </div>
          <div className="card padded">
            {c.routine.map((r, i) => (
              <div key={i} className="routine-row">
                <span>{r.when}</span>
                <span>{r.what}</span>
              </div>
            ))}
          </div>
        </section>
      </div>
    </div>
  )
}

function AddForm({ busy, onSubmit }: { busy: boolean; onSubmit: (a: Partial<Application>) => void }) {
  const [f, setF] = useState({ company: '', role: '', stage: 'applied', next_action: '', next_date: '' })
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (f.company.trim()) onSubmit({ ...f, company: f.company.trim() })
  }
  return (
    <form className="card form" onSubmit={submit} aria-label="Add application">
      <label className="field">Company<input required value={f.company} onChange={set('company')} autoFocus /></label>
      <label className="field">Role<input value={f.role} onChange={set('role')} /></label>
      <label className="field">Stage
        <select value={f.stage} onChange={set('stage')}>
          <option value="drafted">Drafted</option>
          <option value="applied">Applied</option>
          <option value="interviewing">Interviewing</option>
          <option value="offer">Offer</option>
        </select>
      </label>
      <label className="field">Next action<input value={f.next_action} onChange={set('next_action')} placeholder="e.g. Follow up by email" /></label>
      <label className="field">Next date<input type="date" value={f.next_date} onChange={set('next_date')} /></label>
      <div className="form-actions"><button className="pill primary" type="submit" disabled={busy}>Save application</button></div>
    </form>
  )
}
