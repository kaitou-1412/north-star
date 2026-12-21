import { useState } from 'react'
import { api, type Check, type Project } from '../api'
import { CopyButton, Link, SectionError, Skeleton, Toast, useData, useOnline, useToast } from '../ui'

// Projects: public proof for your goals. Progress lives in each project's PLAN.md and
// stays in sync both ways; North Star never keeps its own copy.

const chipTone: Record<Project['status'], string> = { 'No plan yet': 'orange', 'Not started': 'gray', 'In progress': 'blue', Done: 'green' }

function Bar({ value, total }: { value: number; total: number }) {
  const pct = total ? Math.round((value / total) * 100) : 0
  return <div className="bar" role="img" aria-label={`${value} of ${total}`}><div style={{ width: `${pct}%` }} /></div>
}

function Card({ p }: { p: Project }) {
  const href = `/projects/${encodeURIComponent(p.key)}`
  return (
    <article className="card proj-card">
      <div className="proj-head">
        <div className="stack" style={{ gap: 4, minWidth: 0 }}>
          <h3><Link href={href}>{p.name}</Link></h3>
          {p.pitch && <span className="proj-pitch">{p.pitch}</span>}
        </div>
        <span className={'chip ' + chipTone[p.status]}>{p.status}</span>
      </div>
      {p.has_plan ? (
        <div className="stack" style={{ gap: 6 }}>
          <div className="proj-count"><span>{p.progress.chapters_done} of {p.progress.chapters} chapters</span><span className="meta">{p.phases.length} phases</span></div>
          <Bar value={p.progress.chapters_done} total={p.progress.chapters} />
        </div>
      ) : (
        <p className="proj-note">No PLAN.md yet, so there's nothing to count. Give it chapters with Done when lists and progress shows here.</p>
      )}
      <Link href={href} className="next-line">
        <span className="small-label">Next</span>
        <span className="text">{p.now ? `Chapter ${p.now.n}: ${p.now.title}` : p.has_plan ? 'Every chapter is done' : 'Write the plan'}</span>
      </Link>
      <p className="meta" style={{ margin: 0, lineHeight: 1.5 }}>
        {[p.stack, p.folder, p.last_commit ? 'Last commit ' + p.last_commit : 'No commits yet', p.proof_title ? 'Proof for ' + p.proof_title : ''].filter(Boolean).join(' · ')}
      </p>
    </article>
  )
}

export default function Projects() {
  const { data, error, refresh, slow } = useData(api.projects)
  const online = useOnline()
  const [adding, setAdding] = useState(false)
  const [draft, setDraft] = useState({ name: '', category: 'system' as 'system' | 'user', folder: '~/Developer/' })
  const [err, setErr] = useState('')
  if (!data) {
    if (error) return <div className="page"><SectionError what="your projects" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={3} />}</div>
  }
  const system = data.filter((p) => p.category === 'system')
  const user = data.filter((p) => p.category === 'user')
  const next = system.find((p) => p.now) ?? data.find((p) => p.now)
  const add = async () => {
    setErr('')
    try {
      await api.addProject({ name: draft.name, category: draft.category, folder: draft.folder })
      setAdding(false)
      setDraft({ name: '', category: 'system', folder: '~/Developer/' })
      await refresh()
    } catch (e) {
      setErr((e as Error).message)
    }
  }
  const section = (title: string, sub: string, list: Project[], id: string) => (
    <section aria-labelledby={id} className="stack">
      <div className="section-head"><h2 id={id} className="section">{title}</h2><span className="meta">{sub}</span></div>
      <div className="proj-grid">
        {list.map((p) => <Card key={p.key} p={p} />)}
        {list.length === 0 && <p className="meta" style={{ padding: '0 4px' }}>None yet.</p>}
      </div>
    </section>
  )
  return (
    <div className="page">
      <header className="stack" style={{ gap: 6 }}>
        <p className="eyebrow">Career</p>
        <h1 className="title">Projects</h1>
        <p className="lede">Public proof for your goals. Progress lives in each project's PLAN.md and stays in sync both ways: a chapter counts when every box in its Done when list is ticked.</p>
      </header>
      {next?.now && (
        <Link href={`/projects/${encodeURIComponent(next.key)}`} className="next-line card" style={{ marginTop: -12 }}>
          <span className="small-label">Next</span>
          <span className="text">{next.name}, Chapter {next.now.n}: {next.now.title}. {data.length} projects, {data.filter((p) => p.status === 'Done').length} shipped.</span>
        </Link>
      )}
      {section('System', 'Backend and distributed systems: proof of system design depth', system, 'sys-h')}
      {section('User facing', 'Apps people use, for your portfolio once they launch', user, 'uf-h')}
      <section aria-labelledby="add-h" className="card padded-lg stack">
        <h2 id="add-h" className="section">Add a project</h2>
        {!adding ? (
          <div className="btn-row">
            <span className="meta" style={{ flex: 1 }}>Any folder with a PLAN.md whose chapters end in Done when lists.</span>
            <button type="button" className="pill secondary small" disabled={!online} onClick={() => setAdding(true)}>Add project</button>
          </div>
        ) : (
          <div className="stack">
            <div className="form-grid">
              <label className="label"><span>Name</span><input className="field" id="proj-name" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} /></label>
              <label className="label"><span>Folder</span><input className="field" id="proj-folder" value={draft.folder} onChange={(e) => setDraft({ ...draft, folder: e.target.value })} /></label>
            </div>
            <div className="segmented" role="group" aria-label="Kind" style={{ alignSelf: 'flex-start' }}>
              <button type="button" aria-pressed={draft.category === 'system'} onClick={() => setDraft({ ...draft, category: 'system' })}>System</button>
              <button type="button" aria-pressed={draft.category === 'user'} onClick={() => setDraft({ ...draft, category: 'user' })}>User facing</button>
            </div>
            {err && <p className="hint error" role="alert" style={{ padding: 0 }}>{err}</p>}
            <div className="btn-row">
              <button type="button" className="pill primary small" disabled={!draft.name.trim() || !online} onClick={add}>Add</button>
              <button type="button" className="pill secondary small" onClick={() => { setAdding(false); setErr('') }}>Cancel</button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}

export function ProjectPage({ projectKey }: { projectKey: string }) {
  const { data: p, error, refresh, setData, slow } = useData(() => api.project(projectKey))
  const online = useOnline()
  const { toast, show } = useToast()
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  if (!p) {
    if (error) return <div className="page"><SectionError what="this project" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={3} />}</div>
  }
  const tick = async (c: Check, done: boolean, quiet = false) => {
    setBusy(true)
    setErr('')
    try {
      const next = await api.check(p.key, c, done)
      setData(next)
      if (!quiet) {
        const finished = done && next.progress.chapters_done > p.progress.chapters_done
        show({
          text: (done ? 'Ticked in PLAN.md' : 'Unticked in PLAN.md') + (finished && p.now ? `: Chapter ${p.now.n} is done` : '.'),
          undo: () => tick({ ...c }, !done, true),
        })
      }
    } catch (e) {
      // The line changed in the file: show the file's version rather than overwrite it.
      setErr((e as Error).message)
      await refresh()
    } finally {
      setBusy(false)
    }
  }
  const addToday = async () => {
    try {
      const r = await api.projectToday(p.key)
      show({ text: `Added Chapter ${p.now?.n}: ${p.now?.title} to today. Counts toward Project hours.`, undo: () => api.deleteTask(r.task_id) })
    } catch (e) {
      setErr((e as Error).message)
    }
  }
  const prompt = `In ${p.folder}, draft ${p.plan_file || 'PLAN.md'} for the ${p.name.toLowerCase()} in the same format as ~/Developer/workflow-engine/PLAN.md: phases, chapters, and a Done when checklist that ends each chapter.`
  const disabled = busy || !online
  return (
    <div className="page">
      <header className="stack" style={{ gap: 6 }}>
        <Link href="/projects" className="back-link">‹ Projects</Link>
        <h1 className="title">{p.name}</h1>
        {p.pitch && <p className="lede">{p.pitch}</p>}
        <div className="btn-row" style={{ gap: '8px 12px', marginTop: 6 }}>
          <span className="chip blue">{p.category === 'user' ? 'User facing' : 'System'}</span>
          <span className={'chip ' + chipTone[p.status]}>{p.status}</span>
          <span className="meta">{[p.stack, p.plan_path].filter(Boolean).join(' · ')}</span>
        </div>
      </header>
      {err && <p className="hint error" role="alert">{err}</p>}
      {!p.has_plan ? (
        <section aria-labelledby="plan-h" className="card padded-lg stack">
          <h2 id="plan-h" className="section">Give it a plan, and North Star tracks it</h2>
          <p className="proj-note" style={{ maxWidth: 680 }}>Create {p.plan_path} like the workflow engine's: phases, chapters, and a Done when checklist that ends each chapter. Progress, the next chapter{p.proof_title ? ' and the AI path’s proof' : ''} all come from those boxes.</p>
          {p.plan_error && <p className="hint error">{p.plan_error}</p>}
          <span className="meta" style={{ fontWeight: 600 }}>Prompt for Claude Code</span>
          <div className="cmd-row"><code className="cmd" style={{ flex: '1 1 420px' }}>{prompt}</code><CopyButton text={prompt} /></div>
        </section>
      ) : (
        <section aria-label="Progress" className="card padded-lg stack" style={{ gap: 14 }}>
          <div className="header-row">
            <div className="stack" style={{ gap: 2 }}>
              <span className="small-label">Progress</span>
              <span className="big-num">{p.progress.chapters_done} <span>of {p.progress.chapters} chapters</span></span>
            </div>
            <span className="meta">{p.progress.checks_done} of {p.progress.checks} Done when checks · {p.phases.length} phases</span>
          </div>
          <span className="phase-bar" role="img" aria-label={`${p.progress.chapters_done} of ${p.progress.chapters} chapters done across ${p.phases.length} phases`}>
            {p.phases.map((ph) => <span key={ph.name} style={{ flex: `${Math.max(1, ph.total)} 1 0` }}><i style={{ width: `${ph.total ? (ph.done / ph.total) * 100 : 0}%` }} /></span>)}
          </span>
          <span className="meta">Each segment is a phase, sized by its chapters. It moves when boxes are ticked, here or in PLAN.md.</span>
        </section>
      )}
      {p.has_plan && (
        <div className="two-col">
          <div className="stack" style={{ flex: '3 1 420px', gap: 24 }}>
            {p.now ? (
              <section aria-labelledby="now-h" className="card padded-lg stack" style={{ gap: 14 }}>
                <div className="stack" style={{ gap: 4 }}>
                  <span className="small-label">Now · {p.now_phase}</span>
                  <h2 id="now-h" className="section">Chapter {p.now.n}: {p.now.title}</h2>
                </div>
                <div className="stack" style={{ gap: 0 }}>
                  <span className="meta" style={{ fontWeight: 600, paddingBottom: 4 }}>Done when</span>
                  {p.now.checks.map((c) => (
                    <button key={c.line} type="button" role="checkbox" aria-checked={c.done} className={'dw' + (c.done ? ' done' : '')} disabled={disabled} onClick={() => tick(c, !c.done)}>
                      <span className={'check' + (c.done ? ' on' : '')} aria-hidden="true">
                        {c.done && <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="3.5" strokeLinecap="round" strokeLinejoin="round"><path d="M5 12l5 5L20 7" /></svg>}
                      </span>
                      <span className="dw-text">{c.text}</span>
                    </button>
                  ))}
                  {p.now.checks.length === 0 && <p className="meta">This chapter has no Done when boxes yet; add them in PLAN.md.</p>}
                </div>
                <div className="btn-row">
                  <button type="button" className="pill primary small" disabled={!online} onClick={addToday}>Add Chapter {p.now.n} to today, about 2 h</button>
                  <span className="meta" style={{ flex: '1 1 240px', lineHeight: 1.5 }}>In sync both ways: a tick here writes [x] to PLAN.md, and edits in the file show up here.</span>
                </div>
              </section>
            ) : (
              <section className="card padded-lg"><p className="proj-note">Every chapter is done. Ship it, then put it on your portfolio.</p></section>
            )}
            <Toast toast={toast} onDone={() => show(null)} />
            {p.upcoming.length > 0 && (
              <section aria-labelledby="up-h" className="stack">
                <h2 id="up-h" className="section" style={{ padding: '0 4px' }}>Up next</h2>
                <div className="card padded">
                  {p.upcoming.map((u) => <div key={u.n} className="up-row"><span className="num">{u.n}</span><span>{u.title}</span></div>)}
                </div>
              </section>
            )}
          </div>
          <div className="stack" style={{ flex: '2 1 300px', gap: 24 }}>
            <section aria-labelledby="ph-h" className="stack">
              <h2 id="ph-h" className="section" style={{ padding: '0 4px' }}>Phases</h2>
              <div className="card padded">
                {p.phases.map((ph) => (
                  <div key={ph.name} className="phase-row">
                    <span className="ph-dot" style={{ background: ph.done === ph.total && ph.total ? 'var(--good)' : p.now_phase.startsWith(ph.name + ':') ? 'var(--accent)' : 'var(--fill-strong)' }} aria-hidden="true" />
                    <span className="flex"><span className="meta">{ph.name}</span> {ph.title}</span>
                    <span className="meta">{ph.done} of {ph.total}</span>
                  </div>
                ))}
              </div>
            </section>
            <Links p={p} />
          </div>
        </div>
      )}
      {!p.has_plan && <Links p={p} />}
    </div>
  )
}

function Links({ p }: { p: Project }) {
  if (!p.links.length) return null
  return (
    <section aria-labelledby="ln-h" className="stack">
      <h2 id="ln-h" className="section" style={{ padding: '0 4px' }}>Connected to</h2>
      <div className="card padded">
        {p.links.map((l, i) => (
          <div key={i} className="link-row">
            <span className="meta" style={{ fontWeight: 600, fontSize: 12 }}>{l.kind}</span>
            {l.href ? <Link href={l.href}>{l.text}</Link> : <span>{l.text}</span>}
          </div>
        ))}
      </div>
    </section>
  )
}
