import { useEffect, useState } from 'react'
import { api, type ContextDoc } from '../api'
import { SectionError, Skeleton, Toast, useData, useOnline, useToast } from '../ui'

// About me: context.md, the file Claude reads before it plans your day. In sync both
// ways: edit here or in the file. A save never overwrites edits made in the file.

export default function AboutMe() {
  const { data, error, refresh, setData, slow } = useData(api.getContext)
  const online = useOnline()
  const { toast, show } = useToast()
  const [text, setText] = useState<string | null>(null)
  const [conflict, setConflict] = useState<ContextDoc | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')

  // Edits in the file show up here when nothing is being edited on the page.
  useEffect(() => { if (data && text === null) setText(data.body) }, [data, text])
  if (!data || text === null) {
    if (error) return <div className="page"><SectionError what="About me" error={error} retry={refresh} /></div>
    return <div className="page">{slow && <Skeleton blocks={2} />}</div>
  }
  const edited = text !== data.body
  const status = conflict ? ['Changed in the file', 'orange', 'The file changed while you were editing here']
    : edited ? ['Unsaved edits', 'orange', 'Not in the file yet; Claude still reads the saved version']
    : ['In sync', 'green', (data.saved_at ? 'Saved ' + data.saved_at + ' · ' : '') + 'Claude reads this on every Tell Claude run']

  const save = async (force = false) => {
    setBusy(true)
    setErr('')
    const before = data.body
    try {
      const r = await api.putContext(text, conflict && force ? conflict.hash : data.hash, force)
      setData({ ...data, body: text, hash: r.hash, saved_at: r.saved_at, exists: true })
      setConflict(null)
      show({ text: 'Saved to context.md.', undo: async () => { const u = await api.putContext(before, r.hash); setData({ ...data, body: before, hash: u.hash, saved_at: u.saved_at }); setText(before) } })
    } catch (e) {
      // 409: the file changed since this page loaded it. Show both choices.
      const latest = await api.getContext().catch(() => null)
      if (latest && latest.hash !== data.hash) setConflict(latest)
      else setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const reload = () => {
    if (!conflict) return
    setData(conflict)
    setText(conflict.body)
    setConflict(null)
    show({ text: 'Reloaded from context.md; your edits were set aside.' })
  }

  return (
    <div className="page">
      <header className="stack" style={{ gap: 6 }}>
        <h1 className="title">About me</h1>
        <p className="lede">What Claude reads before it plans your day. It is {data.path}, in sync both ways: edit here or in the file.</p>
        <div className="btn-row" style={{ gap: '8px 12px', marginTop: 6 }}>
          <span className={'chip ' + status[1]}>{status[0]}</span>
          <span className="meta">{status[2]}</span>
        </div>
      </header>
      {conflict && (
        <div className="banner" role="alert">
          <div className="banner-body">
            <p className="title2">context.md changed in the file</p>
            <p>You also have unsaved edits here. Reload to take the file's version, or keep yours and overwrite the file.</p>
            <div className="btn-row">
              <button type="button" className="pill primary small" onClick={reload}>Reload from the file</button>
              <button type="button" className="pill secondary small" disabled={busy || !online} onClick={() => save(true)}>Keep mine</button>
            </div>
          </div>
        </div>
      )}
      <section aria-labelledby="ctx-h" className="card padded-lg stack">
        <label id="ctx-h" htmlFor="ctx" className="section" style={{ fontSize: 17 }}>context.md</label>
        <textarea id="ctx" className="field ctx-field" value={text} onChange={(e) => setText(e.target.value)} spellCheck />
        <div className="btn-row">
          <button type="button" className="pill primary" disabled={!edited || busy || !online} onClick={() => save(false)}>Save to context.md</button>
          {edited && <button type="button" className="link-btn small" onClick={() => setText(data.body)}>Discard edits</button>}
          <span className="meta" style={{ flex: '1 1 280px', lineHeight: 1.5 }}>The weekly routine lives in Career, and goals, targets and the AI path on their pages; this file holds what Claude needs to judge a plan.</span>
        </div>
        {err && <p className="hint error" role="alert" style={{ padding: 0 }}>{err}</p>}
      </section>
      <Toast toast={toast} onDone={() => show(null)} />
    </div>
  )
}
