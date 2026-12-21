import { useState } from 'react'
import { api, type LearningItem, type LearningState } from '../api'
import { Link, SectionError, Skeleton, Toast, shortDate, useData, useOnline, useToast } from '../ui'

const COL: Record<string, string> = { done: 'var(--good)', proof: 'var(--warn)', learning: 'var(--accent)', planned: 'var(--fill-strong)' }

export default function AI() {
  const { data, error, refresh, slow } = useData(api.ai)
  const projects = useData(api.projects)
  // Each item at Proof needed has a project in Projects, linked both ways.
  const projectOf = (key: string) => projects.data?.find((p) => p.proof_for === key)
  const online = useOnline()
  const { toast, show } = useToast()
  const [proofFor, setProofFor] = useState<string | null>(null)
  const [url, setUrl] = useState('')
  const [kind, setKind] = useState<'project' | 'blog'>('project')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  if (!data) {
    if (error) return <div className="page"><SectionError what="the AI engineering path" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={3} />}</div>
  }
  const { goal, items, next, segments } = data
  if (!goal) {
    return (
      <div className="page">
        <h1 className="title">AI engineering</h1>
        <p className="lede">No learning path yet. Add one with <code className="cmd">north-star import plan.json</code>.</p>
      </div>
    )
  }
  const count = (s: string) => items.filter((i) => i.status === s).length
  const done = count('done')
  const started = items.some((i) => i.status === 'learning' || (i.kind === 'course' && i.status !== 'planned'))
  const upNext = items.find((i) => i.status === 'proof') ?? items.find((i) => i.status === 'learning') ?? items.find((i) => i.status === 'planned')
  const courses = items.filter((i) => i.kind === 'course')
  const books = items.filter((i) => i.kind === 'book')
  const proven = (l: LearningItem[]) => `${l.filter((i) => i.status === 'done').length} of ${l.length} proven`
  const booksProof = books.filter((i) => i.status === 'proof').length

  const setState = async (it: LearningItem, s: LearningState, text: string) => {
    setBusy(true)
    setErr('')
    const before: LearningState = { status: it.status, finished_at: it.finished_at, proof_url: it.proof_url, proof_kind: it.proof_kind }
    try {
      await api.setLearning(it.key, s)
      show({ text, undo: async () => { await api.setLearning(it.key, before).catch((e: Error) => setErr(e.message)); await refresh() } })
      setProofFor(null)
      setUrl('')
      await refresh()
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const row = (it: LearningItem, i: number) => {
    const chip = {
      planned: ['Not started', 'gray'],
      learning: [it.kind === 'book' ? 'Reading' : 'Studying', 'blue'],
      proof: ['Proof needed' + (it.finished_at ? (it.kind === 'book' ? ' · read ' : ' · finished ') + shortDate(it.finished_at) : ''), 'orange'],
      done: ['Done', 'green'],
    }[it.status]
    const disabled = busy || !online
    return (
      <div key={it.key} className="ai-row">
        <div className="ai-main">
          <span className={'ai-num' + (it.status === 'done' ? ' done' : '')} aria-hidden="true">{i + 1}</span>
          <div className="ai-text">
            <div style={{ display: 'flex', alignItems: 'baseline', gap: 8, flexWrap: 'wrap' }}>
              <span className="title3">{it.title}</span>
              {upNext?.key === it.key && <span className="chip blue">Up next</span>}
            </div>
            <span className="by">{it.authors}</span>
            <span className="proof"><b>Proof:</b> {it.project}{projectOf(it.key) && <> · <Link href={`/projects/${encodeURIComponent(projectOf(it.key)!.key)}`}>Open project</Link></>}</span>
            <span className="det">{it.details}</span>
          </div>
          <div className="ai-side">
            <span className={'chip ' + chip[1]}>{chip[0]}</span>
            {it.status === 'planned' && <button type="button" className="pill secondary small" disabled={disabled}
              onClick={() => setState(it, { status: 'learning', finished_at: '', proof_url: '', proof_kind: '' }, `Started ${it.title}.`)}>Start</button>}
            {it.status === 'learning' && <button type="button" className="pill secondary small" disabled={disabled}
              onClick={() => setState(it, { status: 'proof', finished_at: '', proof_url: '', proof_kind: '' }, `${it.title} moved to Proof needed.`)}>{it.kind === 'book' ? 'Finished reading' : 'Finished course'}</button>}
            {it.status === 'proof' && proofFor !== it.key && <button type="button" className="pill primary small" disabled={disabled}
              onClick={() => { setProofFor(it.key); setUrl(''); setKind('project') }}>Add proof</button>}
            {it.status === 'learning' && <button type="button" className="link-btn small" disabled={disabled} onClick={async () => {
              try {
                const r = await api.learningToday(it.key)
                show({ text: `Added a ${it.kind === 'book' ? 'reading' : 'course'} session of ${it.title} to today, 1 h.`, undo: () => api.deleteTask(r.task_id) })
              } catch (e) { setErr((e as Error).message) }
            }}>Add a session to today</button>}
            {it.status === 'proof' && !projectOf(it.key) && <button type="button" className="link-btn small" disabled={disabled} onClick={async () => {
              try {
                const p = await api.learningProject(it.key)
                await projects.refresh()
                show({ text: `Created “${p.name}” in Projects, linked to ${it.title}.` })
              } catch (e) { setErr((e as Error).message) }
            }}>Create its project</button>}
            {it.status === 'done' && <a href={it.proof_url} target="_blank" rel="noopener noreferrer" style={{ minHeight: 40, display: 'inline-flex', alignItems: 'center', fontSize: 14, fontWeight: 500, textDecoration: 'none' }}>View {it.proof_kind === 'blog' ? 'blog post' : 'project'}</a>}
          </div>
        </div>
        {proofFor === it.key && (
          <form className="proof-form" onSubmit={(e) => { e.preventDefault(); if (url.trim()) setState(it, { status: 'done', finished_at: it.finished_at, proof_url: url.trim(), proof_kind: kind }, `${it.title} is done. Proof saved.`) }}>
            <div className="segmented" role="group" aria-label="Kind of proof" style={{ alignSelf: 'flex-start' }}>
              <button type="button" aria-pressed={kind === 'project'} onClick={() => setKind('project')}>Project</button>
              <button type="button" aria-pressed={kind === 'blog'} onClick={() => setKind('blog')}>Blog post</button>
            </div>
            <label className="label"><span>{kind === 'blog' ? 'Link to the blog post' : 'Link to the project (repo or live demo)'}</span>
              <input className="field" type="url" required autoFocus value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://" /></label>
            <div className="btn-row">
              <button type="submit" className="pill primary small" disabled={disabled || !url.trim()}>Mark done</button>
              <button type="button" className="pill secondary small" onClick={() => setProofFor(null)}>Cancel</button>
              <span className="meta">It must be public, so someone else could look at it.</span>
            </div>
          </form>
        )}
      </div>
    )
  }

  return (
    <div className="page">
      <header className="stack" style={{ gap: 6 }}>
        <p className="eyebrow">Career</p>
        <h1 className="title">AI engineering</h1>
        <p className="lede">Goal: {goal.detail.split('. A course')[0].replace(/^./, (c) => c.toLowerCase())}. Courses first, then books. {started ? 'In progress.' : 'Not started yet: it begins when you press Start on the first course.'}</p>
      </header>

      <section aria-label="Progress" className="card" style={{ padding: '24px 28px', display: 'flex', flexDirection: 'column', gap: 16 }}>
        <div style={{ display: 'flex', alignItems: 'flex-end', justifyContent: 'space-between', gap: 16, flexWrap: 'wrap' }}>
          <div className="stack" style={{ gap: 2 }}>
            <span className="meta" style={{ fontWeight: 500 }}>Proven</span>
            <span style={{ fontFamily: 'var(--display)', fontSize: 32, fontWeight: 600, letterSpacing: '-0.02em', lineHeight: 1.1 }}>{done}<span style={{ fontSize: 20, fontWeight: 500, color: 'var(--muted)' }}> of {items.length}</span></span>
          </div>
          <div className="legend">
            {[['Done', 'done'], ['Proof needed', 'proof'], ['In progress', 'learning'], ['Not started', 'planned']].map(([l, s]) => (
              <span key={s}><i style={{ background: COL[s] }} />{l} {count(s)}</span>
            ))}
          </div>
        </div>
        <div className="seg-track" role="img" aria-label={`${done} of ${items.length} proven, ${count('proof')} need proof, ${count('learning')} in progress`}
          style={{ gridTemplateColumns: `repeat(${Math.max(1, items.length)}, minmax(0, 1fr))` }}>
          {segments.map((s, i) => <span key={i} className={s} style={{ height: 8, borderRadius: 4 }} />)}
        </div>
        {(() => {
          const proofItem = items.find((i) => i.status === 'proof')
          const proj = proofItem ? projectOf(proofItem.key) : undefined
          return proj
            ? <Link href={`/projects/${encodeURIComponent(proj.key)}`} className="next-line"><span className="small-label">Next</span><span className="text">{next}</span></Link>
            : <div className="next-line"><span className="small-label">Next</span><span className="text">{next}</span></div>
        })()}
        <p className="meta" style={{ margin: 0, lineHeight: 1.5 }}>Done means shown. Finishing the last lesson or chapter moves an item to Proof needed; it counts only when its project or blog post is public.</p>
      </section>

      <Toast toast={toast} onDone={() => show(null)} />
      {err && <p className="hint error" role="alert" style={{ padding: 0 }}>{err}</p>}

      <section aria-labelledby="courses-h" className="stack">
        <div className="section-head">
          <h2 id="courses-h" className="section">1 · Courses, the traditional route</h2>
          <span className="meta">{proven(courses)}</span>
        </div>
        <div className="card list">{courses.map(row)}</div>
      </section>

      <section aria-labelledby="books-h" className="stack">
        <div className="section-head">
          <h2 id="books-h" className="section">2 · AI engineering books</h2>
          <span className="meta">{proven(books)}{booksProof ? ` · ${booksProof} ${booksProof === 1 ? 'needs' : 'need'} proof` : ''}</span>
        </div>
        <div className="card list">{books.map(row)}</div>
      </section>
    </div>
  )
}
